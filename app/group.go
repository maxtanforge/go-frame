package app

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"

	"github.com/maxtanforge/go-frame/internal/isnil"
)

// errGroupNotConstructed rejects a zero Group. Only NewGroup creates the
// channels and state every lifecycle method relies on.
var errGroupNotConstructed = errors.New("app: group must be constructed with NewGroup")

// NamedService identifies a critical member of a Group.
type NamedService struct {
	Name    string
	Service Service
}

// Group runs critical services concurrently, once. Any member exit causes Run
// to return so its owner can call Shutdown. Run alone does not drain siblings.
// Child Shutdown and Close callbacks must cooperate with the Service contract.
type Group struct {
	members                    []NamedService
	names                      map[string]bool
	instances                  map[Service]string
	mu                         sync.Mutex
	reserved, started, stopped bool
	runDone                    chan struct{}
	first                      chan error
	runErrors                  []error
	runFinished                []bool
	shutdownOnce               sync.Once
	shutdownDone               chan struct{}
	shutdownErrors             []error
	shutdownFinished           []bool
	closeOnce                  []sync.Once
	closeErrors                []error
}

// NewGroup validates and copies uniquely named services. It may start empty so
// a composition Hook can Add services after their resources become available.
// Run requires at least one member unless the group has already been stopped.
func NewGroup(members ...NamedService) (*Group, error) {
	g := &Group{
		runDone: make(chan struct{}), shutdownDone: make(chan struct{}),
		names: make(map[string]bool, len(members)), instances: make(map[Service]string, len(members)),
	}
	if err := g.Add(members...); err != nil {
		return nil, err
	}
	return g, nil
}

// Pointer identity distinguishes instances. Distinct zero-sized objects
// may share an address, and service values need not be comparable.
func hasIdentity(s Service) bool {
	t := reflect.TypeOf(s)
	return t.Kind() == reflect.Pointer && t.Elem().Size() > 0
}

func (g *Group) indexMembers(members []NamedService) (err error) {
	// Roll back only this batch's accepted prefix on a name or identity conflict.
	accepted := 0
	defer func() {
		if err != nil {
			for _, m := range members[:accepted] {
				delete(g.names, m.Name)
				if hasIdentity(m.Service) {
					delete(g.instances, m.Service)
				}
			}
		}
	}()
	for _, m := range members {
		if strings.TrimSpace(m.Name) == "" || g.names[m.Name] {
			return fmt.Errorf("app: service names must be nonempty and unique: %q", m.Name)
		}
		if isnil.Check(m.Service) {
			return fmt.Errorf("app: service %q is required", m.Name)
		}
		if hasIdentity(m.Service) {
			if previous, exists := g.instances[m.Service]; exists {
				return fmt.Errorf("app: service %q already registered as %q", m.Name, previous)
			}
			g.instances[m.Service] = m.Name
		}
		g.names[m.Name] = true
		accepted++
	}
	return nil
}

// Add registers critical services before Run or any stop call, for example in
// a composition Hook after resources start. Validation is atomic across a batch.
// Accepted services join the group's shutdown/close ownership even if startup
// later fails. Rejected services remain owned by the caller.
func (g *Group) Add(members ...NamedService) error {
	if g == nil {
		return errors.New("app: group is required")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.runDone == nil {
		return errGroupNotConstructed
	}
	if g.reserved || g.started || g.stopped {
		return errors.New("app: group registration is closed")
	}
	if err := g.indexMembers(members); err != nil {
		return err
	}
	g.members = append(g.members, members...)
	return nil
}

// Both Run and pre-start rollback freeze registration under g.mu. Allocate
// lifecycle state once, including for a group stopped before Run.
func (g *Group) freezeLocked() {
	if g.first != nil || g.runDone == nil {
		return
	}
	g.names, g.instances = nil, nil
	n := len(g.members)
	g.first = make(chan error, n)
	g.runErrors = make([]error, n)
	g.runFinished = make([]bool, n)
	g.shutdownErrors = make([]error, n)
	g.shutdownFinished = make([]bool, n)
	g.closeOnce = make([]sync.Once, n)
	g.closeErrors = make([]error, n)
}

// Run starts every member and returns its first exit. A nil early exit is an
// error because each member is critical. Later errors are retained by Shutdown.
func (g *Group) Run() error {
	if err := g.reserveTree(); err != nil {
		return err
	}
	return g.runReserved()
}

// Freeze registration one node at a time before launching any worker. Never
// hold two group mutexes, even if two callers start overlapping graphs.
func (g *Group) reserveTree() error {
	type node struct {
		group *Group
		path  string
	}
	queue := []node{{g, "root"}}
	paths := map[Service]string{g: "root"}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		current := n.group
		current.mu.Lock()
		if current.runDone == nil {
			current.mu.Unlock()
			return errGroupNotConstructed
		}
		if current.reserved {
			current.mu.Unlock()
			return fmt.Errorf("app: %s: group Run may only be called once", n.path)
		}
		current.reserved = true
		current.freezeLocked()
		stopped := current.stopped
		members := current.members
		current.mu.Unlock()
		if stopped {
			continue
		}
		if len(members) == 0 {
			return fmt.Errorf("app: %s: group requires services before Run", n.path)
		}
		for _, m := range members {
			if !hasIdentity(m.Service) {
				continue
			}
			path := n.path + "/" + m.Name
			if first, ok := paths[m.Service]; ok {
				return fmt.Errorf("app: service has multiple owners: %s and %s", first, path)
			}
			paths[m.Service] = path
			if child, ok := m.Service.(*Group); ok {
				queue = append(queue, node{child, path})
			}
		}
	}
	return nil
}

func (g *Group) runReserved() error {
	g.mu.Lock()
	g.started = true
	if g.stopped {
		g.mu.Unlock()
		return nil
	}

	var wg sync.WaitGroup
	for i, m := range g.members {
		wg.Go(func() {
			run := m.Service.Run
			if child, ok := m.Service.(*Group); ok {
				run = child.runReserved
			}
			err := runSafely(run)
			g.mu.Lock()
			if err != nil {
				err = fmt.Errorf("app: run %s: %w", m.Name, err)
			} else if !g.stopped {
				err = fmt.Errorf("app: service %s exited before shutdown", m.Name)
			}
			g.runErrors[i] = err
			g.runFinished[i] = true
			g.mu.Unlock()
			g.first <- err
		})
	}
	go func() { wg.Wait(); close(g.runDone) }()
	g.mu.Unlock()
	return <-g.first
}

func (g *Group) stop() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.stopped {
		g.stopped = true
		g.freezeLocked()
		if !g.started {
			for i := range g.members {
				g.runFinished[i] = true
			}
			// App closes a zero Group it was handed; it has no channel to close.
			if g.runDone != nil {
				close(g.runDone)
			}
		}
	}
}

// Shutdown invokes every child concurrently with the same context, then waits
// for shutdown callbacks and child Run calls within ctx. A member whose Shutdown
// fails is closed while siblings continue draining. For a nested Group that
// exhausts its budget, only pending members are force-closed. The first call owns the child
// shutdown context; later calls only wait using their own budgets. Errors retain
// member names and support errors.Is. Child stop panics become PanicError without
// interrupting sibling cleanup. Nil contexts are rejected.
func (g *Group) Shutdown(ctx context.Context) error {
	if ctx == nil {
		return errors.New("app: shutdown context is required")
	}
	return errors.Join(g.waitForDrain(ctx), g.diagnostics(nil))
}

type stopNode struct {
	group  *Group
	leaves []int
}

// Shutdown and Close use the same breadth-first ownership order, including
// when a malformed graph is unwound before any worker has started.
func (g *Group) stopPlan() []stopNode {
	seen := map[Service]bool{g: true}
	queue := []*Group{g}
	var plan []stopNode
	for len(queue) > 0 {
		group := queue[0]
		queue = queue[1:]
		group.stop()
		node := stopNode{group: group}
		for i, m := range group.members {
			if hasIdentity(m.Service) {
				if seen[m.Service] {
					continue
				}
				seen[m.Service] = true
			}
			if child, ok := m.Service.(*Group); ok {
				queue = append(queue, child)
			} else {
				node.leaves = append(node.leaves, i)
			}
		}
		plan = append(plan, node)
	}
	return plan
}

func (g *Group) waitForDrain(ctx context.Context) error {
	var waits []<-chan struct{}
	var errs []error
	for _, node := range g.stopPlan() {
		group := node.group
		if group.runDone == nil {
			errs = append(errs, errGroupNotConstructed)
			continue
		}
		group.shutdownOnce.Do(func() {
			var wg sync.WaitGroup
			for _, i := range node.leaves {
				m := group.members[i]
				wg.Go(func() {
					err := runSafely(func() error { return planShutdown(m.Service).drain(ctx) })
					if err != nil {
						group.mu.Lock()
						group.shutdownErrors[i] = fmt.Errorf("app: shutdown %s: %w", m.Name, err)
						group.mu.Unlock()
						group.closeMember(i)
					}
					group.mu.Lock()
					group.shutdownFinished[i] = true
					group.mu.Unlock()
				})
			}
			go func() { wg.Wait(); close(group.shutdownDone) }()
		})
		waits = append(waits, group.shutdownDone, group.runDone)
	}
	for _, done := range waits {
		select {
		case <-done:
			continue
		default:
		}
		select {
		case <-done:
		case <-ctx.Done():
			return errors.Join(append(errs, ctx.Err())...)
		}
	}
	return errors.Join(errs...)
}
func (g *Group) diagnostics(reportedRunErr error) error {
	return g.collectDiagnostics(reportedRunErr, make(map[*Group]bool), false)
}

func (g *Group) collectDiagnostics(reportedRunErr error, seen map[*Group]bool, onlyClose bool) error {
	if seen[g] {
		return nil
	}
	seen[g] = true

	g.mu.Lock()
	errs := append([]error(nil), g.closeErrors...)
	var runErrors []error
	if !onlyClose {
		errs = append(errs, g.shutdownErrors...)
		runErrors = append([]error(nil), g.runErrors...)
	}
	members := g.members
	g.mu.Unlock()
	for i, member := range members {
		var runErr error
		if !onlyClose {
			runErr = runErrors[i]
			// Run returns the same wrapped member error stored in this slice.
			if runErr != nil && runErr != reportedRunErr { //nolint:errorlint // 身份比较:Run 返回的就是存放在这里的同一个错误值,比较包装链是否相等不是判断意图
				errs = append(errs, runErr)
			}
		}
		if child, ok := member.Service.(*Group); ok {
			if childErr := child.collectDiagnostics(errors.Unwrap(runErr), seen, onlyClose); childErr != nil {
				errs = append(errs, fmt.Errorf("app: group %s: %w", member.Name, childErr))
			}
		}
	}
	return errors.Join(errs...)
}

// On budget exhaustion, only members that still have work in flight need Close.
func (g *Group) closePending() { g.closeMembers(true) }

func (g *Group) closeMembers(pendingOnly bool) {
	var wg sync.WaitGroup
	for _, node := range g.stopPlan() {
		group := node.group
		group.mu.Lock()
		for _, i := range node.leaves {
			if !pendingOnly || !group.runFinished[i] || !group.shutdownFinished[i] {
				wg.Go(func() { group.closeMember(i) })
			}
		}
		group.mu.Unlock()
	}
	wg.Wait()
}

// Close calls each child's immediate Close at most once and caches all errors,
// including PanicError diagnostics from child panics.
// It does not wait for Run; each child Close must promptly unblock its Run.
func (g *Group) Close() error {
	if g.runDone == nil {
		return errGroupNotConstructed
	}
	g.closeMembers(false)
	return g.collectDiagnostics(nil, make(map[*Group]bool), true)
}

func (g *Group) closeMember(i int) {
	g.closeOnce[i].Do(func() {
		m := g.members[i]
		if err := runSafely(m.Service.Close); err != nil {
			g.mu.Lock()
			g.closeErrors[i] = fmt.Errorf("app: close %s: %w", m.Name, err)
			g.mu.Unlock()
		}
	})
}

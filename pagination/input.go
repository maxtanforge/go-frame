package pagination

// Policy defines defaults and upper bounds for one group of list endpoints.
type Policy struct {
	DefaultSize int64 `json:"default_size"`
	Limits
}

// DefaultPolicy starts at page one with 20 rows per page.
func DefaultPolicy() Policy { return Policy{DefaultSize: 20, Limits: DefaultLimits()} }

// Validate checks that the default page fits the configured limits.
func (p Policy) Validate() error {
	_, err := NewWindow(1, p.DefaultSize, p.Limits)
	return err
}

// Input embeds the wire fields in a DTO. The request decoder applies defaults
// only for absent fields and binds the checked window once.
type Input struct {
	Current int64  `json:"current" v:"gte=1" label:"页码"`
	Size    int64  `json:"size" v:"gte=1" label:"每页数量"`
	window  Window `json:"-"`
}

// Bind constructs an input from explicit, already defaulted values.
func (p Policy) Bind(current, size int64) (Input, error) {
	if p.DefaultSize < 1 || p.DefaultSize > p.MaxSize {
		return Input{}, ErrInvalid
	}
	w, err := NewWindow(current, size, p.Limits)
	if err != nil {
		return Input{}, err
	}
	return Input{Current: current, Size: size, window: w}, nil
}

// Window returns the bound window. Unbound or modified fields are rejected.
func (in Input) Window() (Window, error) {
	if in.Current == 0 || in.Current != in.window.Current() || in.Size != in.window.Size() {
		return Window{}, ErrInvalid
	}
	return in.window, nil
}

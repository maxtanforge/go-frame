package tags_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/maxtanforge/go-frame/optional"
	"github.com/maxtanforge/go-frame/validation"
	"github.com/maxtanforge/go-frame/validation/tags"
	"github.com/stretchr/testify/require"
)

type completeInput struct {
	Name  string `v:"required,min=3" label:"名称"`
	Price int64  `v:"gte=0" label:"价格"`
}

func TestRejectMisplacedPresenceWrapper(t *testing.T) {
	for _, typ := range []reflect.Type{
		reflect.TypeFor[optional.Field[string]](),
		reflect.TypeFor[struct{ Name *optional.Field[string] }](),
		reflect.TypeFor[struct{ Names []optional.Field[string] }](),
		reflect.TypeFor[struct{ Names []*optional.Field[string] }](),
		reflect.TypeFor[struct {
			Name optional.Field[optional.Field[string]]
		}](),
		reflect.TypeFor[struct{ optional.Field[string] }](),
	} {
		t.Run(typ.String(), func(t *testing.T) {
			_, err := tags.Prepare(typ)
			require.ErrorIs(t, err, validation.ErrSchema)
		})
	}
	_, err := tags.Prepare(reflect.TypeFor[struct{ Names optional.Field[[]string] }]())
	require.NoError(t, err)
}

func TestTimeDefaultDeclaration(t *testing.T) {
	type valid struct {
		Day *time.Time `input:"trim,time=date" d:"2024-02-29"`
		At  time.Time  `input:"time=datetime" d:"2026-01-02 03:04:05"`
		UTC time.Time  `input:"time=rfc3339" d:"2026-01-02T03:04:05Z"`
	}
	_, err := tags.Prepare(reflect.TypeFor[valid]())
	require.NoError(t, err)
	for _, typ := range []reflect.Type{
		reflect.TypeFor[struct {
			Day time.Time `input:"time=date" d:"2023-02-29"`
		}](),
		reflect.TypeFor[struct {
			Day time.Time `input:"time=unknown" d:"0"`
		}](),
		reflect.TypeFor[struct {
			Day time.Time `input:"time=date,time=date" d:"2024-02-29"`
		}](),
		reflect.TypeFor[struct {
			Day time.Time `d:"253402300800000"`
		}](),
	} {
		_, err := tags.Prepare(typ)
		require.ErrorIs(t, err, validation.ErrSchema)
	}
}

func TestNestedOnlyCustomValidation(t *testing.T) {
	type input struct {
		Rows []*orderedChild `json:"rows"`
	}
	p, err := tags.Prepare(reflect.TypeFor[input]())
	require.NoError(t, err)
	fields, custom := p.Collect(&input{Rows: []*orderedChild{{N: 1}}}, nil)
	require.NoError(t, fields)
	var issues *validation.Errors
	require.ErrorAs(t, custom, &issues)
	require.Equal(t, "child custom", issues.FirstMessage())
}

func TestPreparedDefaultsAndOptional(t *testing.T) {
	_, err := tags.Prepare(reflect.TypeFor[struct {
		Size int `d:"0" v:"gte=1"`
	}]())
	require.ErrorIs(t, err, validation.ErrSchema)
	type patch struct {
		Flag  optional.Field[bool] `v:"required"`
		Other *bool                `v:"required"`
	}
	p, err := tags.Prepare(reflect.TypeFor[patch]())
	require.NoError(t, err)
	no := false
	require.NoError(t, p.Validate(&patch{Other: &no}, nil))
	require.ErrorIs(t, p.Validate(&patch{Other: &no, Flag: optional.Field[bool]{Present: true, Null: true}}, nil), validation.ErrInvalid)
}

func (v *completeInput) Validate(c *validation.Context) {
	if c.Decoded("Price") && v.Price < 0 {
		c.Add("Price", "business", "业务价格不合法")
	}
}

func TestPreparedAllRulesAndCustom(t *testing.T) {
	p, err := tags.Prepare(reflect.TypeFor[completeInput]())
	require.NoError(t, err)
	err = p.Validate(&completeInput{Price: -1}, nil)
	var all *validation.Errors
	require.ErrorAs(t, err, &all)
	require.Len(t, all.Issues(), 4)
	require.Equal(t, "名称不能为空", all.Issues()[0].Message)
}
func TestPreparedRejectsUnknownRulesBeforeServing(t *testing.T) {
	_, err := tags.Prepare(reflect.TypeFor[struct {
		Name string `v:"required_if=Other x"`
	}]())
	require.ErrorIs(t, err, validation.ErrSchema)
}

func TestPreparedRejectsMalformedNumericOneof(t *testing.T) {
	_, err := tags.Prepare(reflect.TypeFor[struct {
		N int `v:"oneof=0 nope"`
	}]())
	require.ErrorIs(t, err, validation.ErrSchema)
}
func TestPreparedDiveSkipsInvalidElement(t *testing.T) {
	type input struct {
		IDs []int `v:"dive,min=1"`
	}
	p, err := tags.Prepare(reflect.TypeFor[input]())
	require.NoError(t, err)
	states := map[string]validation.FieldState{"IDs": {Path: validation.Path{"ids"}, Present: true, Decoded: true}, "IDs[0]": {Path: validation.Path{"ids", 0}, Present: true, Invalid: true}}
	require.NoError(t, p.Validate(&input{IDs: []int{0}}, states))
}
func TestPreparedPointerOmitEmptyUsesPointerPresence(t *testing.T) {
	type input struct {
		N *int `v:"omitempty,min=1"`
	}
	p, err := tags.Prepare(reflect.TypeFor[input]())
	require.NoError(t, err)
	n := 0
	require.ErrorIs(t, p.Validate(&input{N: &n}, nil), validation.ErrInvalid)
}
func TestPreparedWorkloadBound(t *testing.T) {
	type input struct {
		IDs []int `v:"dive,min=1"`
	}
	p, err := tags.Prepare(reflect.TypeFor[input]())
	require.NoError(t, err)
	require.Error(t, p.Validate(&input{IDs: make([]int, 65537)}, nil))
}

type orderedChild struct {
	N int `v:"min=1"`
}

func (c *orderedChild) Validate(ctx *validation.Context) { ctx.Add("N", "child", "child custom") }

type orderedParent struct {
	Child orderedChild
	N     int `v:"min=1"`
}

func (p *orderedParent) Validate(ctx *validation.Context) {
	if ctx.Valid("N") {
		ctx.Add("N", "unexpected", "invalid state was lost")
	}
	ctx.Add("N", "parent", "parent custom")
}
func TestPreparedCollectSeparatesCustomOrder(t *testing.T) {
	p, e := tags.Prepare(reflect.TypeFor[orderedParent]())
	require.NoError(t, e)
	fields, custom := p.Collect(&orderedParent{}, nil)
	var f, c *validation.Errors
	require.ErrorAs(t, fields, &f)
	require.ErrorAs(t, custom, &c)
	require.Len(t, f.Issues(), 2)
	require.Len(t, c.Issues(), 2)
	require.Equal(t, "child", c.Issues()[0].Code)
	require.Equal(t, "parent", c.Issues()[1].Code)
}
func TestPreparedDefaultTimeAndPointer(t *testing.T) {
	_, e := tags.Prepare(reflect.TypeFor[struct {
		At time.Time `d:"1234"`
		N  *int      `d:"0" v:"required"`
	}]())
	require.NoError(t, e)
}
func TestPreparedCustomBudgetAndWorkload(t *testing.T) {
	p, e := tags.Prepare(reflect.TypeFor[orderedParent](), tags.Options{MaxCustomIssues: 1})
	require.NoError(t, e)
	require.ErrorIs(t, p.Validate(&orderedParent{}, nil), validation.ErrLimit)
	p, e = tags.Prepare(reflect.TypeFor[struct {
		IDs []int `v:"dive,min=1"`
	}](), tags.Options{MaxWork: 4})
	require.NoError(t, e)
	require.ErrorIs(t, p.Validate(&struct {
		IDs []int `v:"dive,min=1"`
	}{IDs: []int{1, 2, 3}}, nil), tags.ErrLimit)
}

func TestPreparedInvalidStateSuppressesPresent(t *testing.T) {
	type input struct {
		N optional.Field[int] `v:"present"`
	}
	p, e := tags.Prepare(reflect.TypeFor[input]())
	require.NoError(t, e)
	states := map[string]validation.FieldState{"N": {Path: validation.Path{"n"}, Present: true, Null: true, Invalid: true}}
	require.NoError(t, p.Validate(&input{N: optional.Field[int]{Present: true, Null: true}}, states))
}
func TestPreparedPresentDefaultConflictAfterOmitEmpty(t *testing.T) {
	_, e := tags.Prepare(reflect.TypeFor[struct {
		N int `d:"0" v:"omitempty,present"`
	}]())
	require.ErrorIs(t, e, validation.ErrSchema)
}

type LegacyPreparedInput struct{ N int }

func (*LegacyPreparedInput) Validate() error { return nil }
func TestPreparedRejectsLegacyCustomMethod(t *testing.T) {
	_, e := tags.Prepare(reflect.TypeFor[LegacyPreparedInput]())
	require.ErrorIs(t, e, validation.ErrSchema)
}

type EmbeddedCustomInput struct{ N int }

func (*EmbeddedCustomInput) Validate(*validation.Context) {}
func TestPreparedRejectsFlattenedCustomMethod(t *testing.T) {
	_, e := tags.Prepare(reflect.TypeFor[struct{ EmbeddedCustomInput }]())
	require.ErrorIs(t, e, validation.ErrSchema)
}

type EmbeddedPair struct {
	A int
	B int
}

func TestPreparedFlattenedFieldBudget(t *testing.T) {
	_, e := tags.Prepare(reflect.TypeFor[struct{ EmbeddedPair }](), tags.Options{MaxFields: 2})
	require.NoError(t, e)
}

type WrappedCustom struct{ N int }

func (*WrappedCustom) Validate(c *validation.Context) {
	c.Merge(errors.Join(validation.NewErrors(validation.Issue{Code: "business", Message: "private"}), context.DeadlineExceeded))
}
func TestPreparedPreservesWrappedCustomFailure(t *testing.T) {
	p, e := tags.Prepare(reflect.TypeFor[WrappedCustom]())
	require.NoError(t, e)
	require.ErrorIs(t, p.Validate(&WrappedCustom{}, nil), context.DeadlineExceeded)
}

type wrongCustom struct{ Value string }

func (*wrongCustom) Validate(*validation.Context) error { return errors.New("not called") }

func TestInvalidValidateSignatureFailsPreparation(t *testing.T) {
	for _, typ := range []reflect.Type{
		reflect.TypeFor[wrongCustom](),
		reflect.TypeFor[struct{ Items []wrongCustom }](),
		reflect.TypeFor[struct {
			Child optional.Field[LegacyPreparedInput]
		}](),
	} {
		_, err := tags.Prepare(typ)
		require.ErrorIs(t, err, validation.ErrSchema, "%v", typ)
	}
}

type checkedItems []orderedChild

func (s checkedItems) Validate(c *validation.Context) {
	if len(s) > 0 {
		c.Add("", "list", "列表校验")
	}
}

func TestNamedSliceCustomRunsAfterElements(t *testing.T) {
	type dto struct{ Items optional.Field[checkedItems] }
	p, err := tags.Prepare(reflect.TypeFor[dto]())
	require.NoError(t, err)
	require.NoError(t, p.Validate(dto{}, nil))
	var issues *validation.Errors
	require.ErrorAs(t, p.Validate(dto{Items: optional.Field[checkedItems]{Present: true, Value: checkedItems{{N: 1}}}}, nil), &issues)
	got := issues.Issues()
	require.Len(t, got, 2)
	require.Equal(t, "child", got[0].Code)
	require.Equal(t, "list", got[1].Code)
}

type pointerCustom struct{ Count *int }

func (s *pointerCustom) Validate(c *validation.Context) {
	if c.Valid("Count") != (s.Count != nil) || c.Decoded("Count") != (s.Count != nil) || c.Null("Count") != (s.Count == nil) {
		c.Add("Count", "validation", "指针状态不一致")
	}
}

func TestDirectCustomPointerStates(t *testing.T) {
	p, err := tags.Prepare(reflect.TypeFor[pointerCustom]())
	require.NoError(t, err)
	require.NoError(t, p.Validate(pointerCustom{}, nil))
	require.NoError(t, p.Validate(pointerCustom{Count: new(int)}, nil))
}

type parentWithHook struct {
	ContactPhone `json:"contact"`
}

func (*parentWithHook) Validate(*validation.Context) {}

func TestRejectEmbeddedCustomValidator(t *testing.T) {
	for _, typ := range []reflect.Type{
		reflect.TypeFor[struct {
			EmbeddedCustomInput `json:"child"`
		}](),
		reflect.TypeFor[struct {
			*EmbeddedCustomInput `json:"-"`
		}](),
		reflect.TypeFor[parentWithHook](),
		reflect.TypeFor[struct {
			ContactName  `json:"name_info"`
			ContactPhone `json:"phone_info"`
		}](),
	} {
		_, err := tags.Prepare(typ)
		require.ErrorIs(t, err, validation.ErrSchema, "%v", typ)
	}
	_, err := tags.Prepare(reflect.TypeFor[struct {
		Child EmbeddedCustomInput `json:"child"`
	}]())
	require.NoError(t, err)
}

type ContactName struct{ Name string }

func (v ContactName) Validate(c *validation.Context) {
	if v.Name == "" {
		c.Add("Name", "required", "缺少姓名")
	}
}

type ContactPhone struct{ Phone string }

func (v *ContactPhone) Validate(c *validation.Context) {
	if v.Phone == "" {
		c.Add("Phone", "required", "缺少电话")
	}
}

func TestNamedChildrenWithIndependentValidators(t *testing.T) {
	// Neither method is promoted: the parent has two equally deep candidates.
	type contact struct {
		Name  ContactName  `json:"name_info"`
		Phone ContactPhone `json:"phone_info"`
	}
	plan, err := tags.Prepare(reflect.TypeFor[contact]())
	require.NoError(t, err)
	var issues *validation.Errors
	require.ErrorAs(t, plan.Validate(contact{}, nil), &issues)
	got := issues.Issues()
	require.Len(t, got, 2)
	require.Equal(t, validation.Path{"name_info", "name"}, got[0].Path)
	require.Equal(t, validation.Path{"phone_info", "phone"}, got[1].Path)
}

type nestedCheck struct {
	Detail *struct {
		Days int `json:"bill_days" v:"present"`
	} `json:"detail"`
}

func (d nestedCheck) Validate(c *validation.Context) {
	if !c.Present("Detail.Days") {
		c.Add("Detail.Days", "required", "业务要求天数")
	}
}

func TestAbsentCustomPathsRespectBudget(t *testing.T) {
	plan, err := tags.Prepare(reflect.TypeFor[nestedCheck](), tags.Options{MaxWork: 2})
	require.NoError(t, err)
	require.ErrorIs(t, plan.Validate(nestedCheck{}, nil), validation.ErrLimit)
}

func TestAbsentPathsAreDeclaredButDoNotTriggerFieldRules(t *testing.T) {
	plan, err := tags.Prepare(reflect.TypeFor[nestedCheck]())
	require.NoError(t, err)
	fields, custom := plan.Collect(nestedCheck{}, nil)
	require.NoError(t, fields)
	var errors *validation.Errors
	require.ErrorAs(t, custom, &errors)
	require.Equal(t, validation.Path{"detail", "bill_days"}, errors.Issues()[0].Path)
}

type wrongPath struct{ Detail *struct{ Days int } }

func (d wrongPath) Validate(c *validation.Context) { c.Present("Detail.Unknown") }

func TestMissingAncestorDoesNotHideTypos(t *testing.T) {
	require.ErrorIs(t, tags.New().Validate(wrongPath{}), validation.ErrSchema)
}

type ContactRecord struct {
	Contact ContactPhone `json:"contact"`
	Kind    string       `json:"kind"`
}

func (r *ContactRecord) Validate(c *validation.Context) {
	if r.Kind == "" {
		c.Add("Kind", "required", "请选择类型")
	}
}

type ContactValue struct {
	Contact ContactName `json:"contact"`
	Kind    string      `json:"kind"`
}

func (r ContactValue) Validate(c *validation.Context) {
	if r.Kind == "" {
		c.Add("Kind", "required", "请选择类型")
	}
}

type OtherMethod struct{ N int }

func (OtherMethod) Validate(string) bool { return true }

func TestNamedChildRunsOnceBeforeParent(t *testing.T) {
	for _, record := range []any{ContactRecord{}, ContactValue{}} {
		var issues *validation.Errors
		require.ErrorAs(t, tags.New().Validate(record), &issues)
		got := issues.Issues()
		require.Len(t, got, 2)
		require.Equal(t, "contact", got[0].Path[0])
		require.Equal(t, validation.Path{"kind"}, got[1].Path)
	}
	require.NoError(t, tags.New().Validate(OtherMethod{}))
}

type indexedPrices []int

func (p indexedPrices) Validate(c *validation.Context) {
	if len(p) > 0 && c.Valid("[0]") && p[0] < 0 {
		c.Add("[0]", "min", "价格无效")
	}
}

func TestAbsoluteIssuePathInsideNamedSlice(t *testing.T) {
	type item struct {
		Prices indexedPrices `json:"unit_prices"`
	}
	type batch struct {
		Items []item `json:"lines"`
	}
	var issues *validation.Errors
	require.ErrorAs(t, tags.New().Validate(batch{Items: []item{{}, {Prices: indexedPrices{-1}}}}), &issues)
	require.Equal(t, validation.Path{"lines", 1, "unit_prices", 0}, issues.Issues()[0].Path)
}

func TestValidationDefaultsAreIndependent(t *testing.T) {
	base := tags.Options{Language: "en", MaxWork: 30, MaxCustomIssues: 2, Messages: map[string]string{"Item.required": "required", "Item.type": "not a number"}}
	local := tags.Options{MaxWork: 12, Messages: map[string]string{"Item.type": "invalid item"}}
	got := local.WithDefaults(base)
	require.Equal(t, "en", got.Language)
	require.Equal(t, 2, got.MaxCustomIssues)
	require.Equal(t, 12, got.MaxWork)
	require.Equal(t, "required", got.Messages["Item.required"])
	require.Equal(t, "invalid item", got.Messages["Item.type"])
	got.Messages["Item.type"] = "changed"
	require.Equal(t, "invalid item", local.Messages["Item.type"])
	require.Equal(t, "not a number", base.Messages["Item.type"])
	cleared := tags.Options{Messages: map[string]string{}}.WithDefaults(base)
	require.Empty(t, cleared.Messages)
}

func TestPreparedRejectsMalformedStatesEvenOnSuccess(t *testing.T) {
	type validInput struct {
		Number int `v:"gte=0"`
	}
	rules, err := tags.Prepare(reflect.TypeFor[validInput]())
	require.NoError(t, err)
	for _, s := range []validation.FieldState{
		{Path: validation.Path{"number", -1}, Decoded: true},
		{Path: validation.Path{"number"}, Label: "bad\nlabel", Decoded: true},
	} {
		fields, custom := rules.Collect(&validInput{Number: 1}, map[string]validation.FieldState{"Number": s})
		require.ErrorIs(t, fields, validation.ErrSchema)
		require.NoError(t, custom)
	}
}

type checkedLine struct {
	Units int `json:"qty" v:"gt=0"`
}

type checkedOrder struct {
	Lines []checkedLine `json:"lines"`
}

func (o *checkedOrder) Validate(c *validation.Context) {
	if c.Invalid("Lines") && c.Valid("Lines[1].Units") {
		c.Add("Lines[1].Units", "pair", "另一项数量无效")
	}
}

func TestPreparedCollectKeepsInputStatesIndependent(t *testing.T) {
	rules, err := tags.Prepare(reflect.TypeFor[checkedOrder]())
	require.NoError(t, err)
	order := checkedOrder{Lines: []checkedLine{{Units: 0}, {Units: 1}}}
	states := map[string]validation.FieldState{
		"Lines":          {Path: validation.Path{"lines"}, Decoded: true},
		"Lines[0]":       {Path: validation.Path{"lines", 0}, Decoded: true},
		"Lines[0].Units": {Path: validation.Path{"lines", 0, "qty"}, Decoded: true},
		"Lines[1]":       {Path: validation.Path{"lines", 1}, Decoded: true},
		"Lines[1].Units": {Path: validation.Path{"lines", 1, "qty"}, Decoded: true},
	}
	fields, custom := rules.Collect(&order, states)
	var f, c *validation.Errors
	require.ErrorAs(t, fields, &f)
	require.ErrorAs(t, custom, &c)
	require.Equal(t, validation.Path{"lines", 0, "qty"}, f.Issues()[0].Path)
	require.Equal(t, validation.Path{"lines", 1, "qty"}, c.Issues()[0].Path)
	for _, s := range states {
		require.False(t, s.Invalid)
	}
	order.Lines[0].Units = 2
	require.NoError(t, rules.Validate(&order, states))
	states["Lines[0].Units"].Path[2] = "changed"
	require.Equal(t, validation.Path{"lines", 0, "qty"}, f.Issues()[0].Path)
}

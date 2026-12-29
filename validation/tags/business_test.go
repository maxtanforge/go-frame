package tags_test

import (
	"reflect"
	"testing"

	"github.com/maxtanforge/go-frame/validation"
	"github.com/maxtanforge/go-frame/validation/tags"
	"github.com/stretchr/testify/require"
)

func TestBusinessRuleLengths(t *testing.T) {
	type input struct {
		Name string `json:"name" v:"utf16max=2"`
		Memo string `json:"memo" v:"bytesmax=3"`
	}
	p, err := tags.Prepare(reflect.TypeFor[input]())
	require.NoError(t, err)
	require.NoError(t, p.Validate(input{"😀", "名"}, nil))
	err = p.Validate(input{"a😀", "😀"}, nil)
	var errs *validation.Errors
	require.ErrorAs(t, err, &errs)
	require.Len(t, errs.Issues(), 2)
	require.Equal(t, "max", errs.Issues()[0].Code)
	require.NotContains(t, err.Error(), "😀")
}

func TestOnlyWhenProvided(t *testing.T) {
	type input struct {
		Name string `json:"name" v:"ifpresent,required,utf16max=4"`
	}
	p, err := tags.Prepare(reflect.TypeFor[input]())
	require.NoError(t, err)
	check := func(name string, s validation.FieldState) error {
		s.Path = validation.Path{"name"}
		return p.Validate(input{name}, map[string]validation.FieldState{"Name": s})
	}
	require.NoError(t, check("", validation.FieldState{}))
	require.ErrorIs(t, check("", validation.FieldState{Present: true, Null: true}), validation.ErrInvalid)
	require.ErrorIs(t, check("", validation.FieldState{Present: true, Decoded: true}), validation.ErrInvalid)
	require.NoError(t, check("🧭", validation.FieldState{Present: true, Decoded: true}))
}

func TestUniquePointsToSecondOccurrence(t *testing.T) {
	type input struct {
		IDs []string `json:"ids" v:"unique,dive,required"`
	}
	p, err := tags.Prepare(reflect.TypeFor[input](), tags.Options{Messages: map[string]string{"IDs[].unique": "重复编号"}})
	require.NoError(t, err)
	require.NoError(t, p.Validate(input{[]string{"A", "a"}}, nil))
	var issues *validation.Errors
	require.ErrorAs(t, p.Validate(input{[]string{"private", "b", "private"}}, nil), &issues)
	require.Len(t, issues.Issues(), 1)
	issue := issues.Issues()[0]
	require.Equal(t, "unique", issue.Code)
	require.Equal(t, "重复编号", issue.Message)
	require.Equal(t, validation.Path{"ids", 2}, issue.Path)
}

func TestRejectInvalidBusinessRules(t *testing.T) {
	for _, v := range []any{
		struct {
			N int `v:"bytesmax=3"`
		}{}, struct {
			S string `v:"utf16max=-1"`
		}{},
		struct {
			S string `v:"utf16max=1.5"`
		}{}, struct {
			S string `v:"bytesmax=3" d:"😀"`
		}{},
		struct {
			IDs []*string `v:"unique"`
		}{}, struct {
			IDs []int `v:"unique,unique"`
		}{},
		struct {
			Name string `v:"ifpresent"`
		}{}, struct {
			Name string `v:"required,ifpresent"`
		}{},
		struct {
			Name string `v:"ifpresent,required" d:"X"`
		}{}, struct {
			Name string `v:"ifpresent,present"`
		}{},
	} {
		_, err := tags.Prepare(reflect.TypeOf(v))
		require.ErrorIs(t, err, validation.ErrSchema, "%T", v)
	}
}

func TestRuleTemplatesUseDeclaredMetadataOnly(t *testing.T) {
	type edit struct {
		Name   string   `json:"name" v:"required,utf16max=1" label:"姓名"`
		Labels []string `json:"labels" v:"dive,bytesmax=1" label:"标签"`
		Title  string   `json:"title" v:"required" msg:"标题必填"`
	}
	messages := map[string]string{"*.utf16max": "{label}最多{param}个码元", "*.bytesmax": "{label}最多{param}字节", "*.required": "请填写{label}"}
	p, err := tags.Prepare(reflect.TypeFor[edit](), tags.Options{Messages: messages})
	require.NoError(t, err)
	messages["*.required"] = "changed"
	var issues *validation.Errors
	require.ErrorAs(t, p.Validate(edit{Name: "private", Labels: []string{"a", "中"}}, nil), &issues)
	got := issues.Issues()
	require.Len(t, got, 3)
	require.Equal(t, "姓名最多1个码元", got[0].Message)
	require.Equal(t, "标签最多1字节", got[1].Message)
	require.Equal(t, "标题必填", got[2].Message)
	require.ErrorAs(t, p.Validate(edit{}, nil), &issues)
	require.Equal(t, "请填写姓名", issues.FirstMessage())
	_, err = tags.Prepare(reflect.TypeFor[edit](), tags.Options{Messages: map[string]string{"*.required": "{input}"}})
	require.ErrorIs(t, err, validation.ErrSchema)
}

func TestUniqueMessageUsesCollectionKeyAndKeepsDuplicatePath(t *testing.T) {
	type line struct {
		IDs []int `json:"ids" v:"unique" msg:"行内消息"`
	}
	type input struct {
		Lines []line `json:"lines"`
	}
	for _, tc := range []struct {
		messages map[string]string
		want     string
	}{
		{map[string]string{"Lines[].IDs.unique": "编号重复", "*.unique": "默认消息"}, "编号重复"},
		{map[string]string{"Lines[0].IDs.unique": "首行编号重复", "Lines[].IDs.unique": "编号重复"}, "首行编号重复"},
		{map[string]string{"Lines[].IDs[].unique": "元素重复", "Lines[].IDs.unique": "编号重复"}, "元素重复"},
		{map[string]string{"Lines[0].IDs[1].unique": "第二项重复", "Lines[].IDs[].unique": "元素重复"}, "第二项重复"},
		{map[string]string{"*.unique": "默认消息"}, "行内消息"},
	} {
		p, err := tags.Prepare(reflect.TypeFor[input](), tags.Options{Messages: tc.messages})
		require.NoError(t, err)
		var issues *validation.Errors
		require.ErrorAs(t, p.Validate(input{[]line{{[]int{7, 7}}}}, nil), &issues)
		require.Equal(t, tc.want, issues.FirstMessage())
		require.Equal(t, validation.Path{"lines", 0, "ids", 1}, issues.Issues()[0].Path)
	}
}

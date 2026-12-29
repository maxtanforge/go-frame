package convert_test

import (
	"testing"

	"github.com/maxtanforge/go-frame/convert"
)

func BenchmarkProjection(b *testing.B) {
	row := &record{Identity: &Identity{ID: "7"}, PrevName: "Ada", Active: true}
	project, err := convert.Prepare[summary, *record]()
	if err != nil {
		b.Fatal(err)
	}
	b.Run("To", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := convert.To[summary](row); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Prepared", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := project(row); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Slice100", func(b *testing.B) {
		rows := make([]*record, 100)
		for i := range rows {
			rows[i] = row
		}
		b.ReportAllocs()
		for b.Loop() {
			if _, err := convert.Slice[summary](rows); err != nil {
				b.Fatal(err)
			}
		}
	})
}

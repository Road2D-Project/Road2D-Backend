package configuration_test

import (
	"errors"
	"strings"
	"testing"

	"Road-To-Destination-BE/internal/testutil"
	"Road-To-Destination-BE/module/share/configuration"
	"Road-To-Destination-BE/module/share/configuration/version"
	"Road-To-Destination-BE/module/share/search"

	"golang.org/x/text/unicode/norm"
	"gorm.io/gorm"
)

func TestSearchMigrationRequiresBothExtensionsAndNormalizesLiteralPhrases(t *testing.T) {
	db := testutil.Postgres(t)
	for range 2 {
		if err := configuration.AutoMigrate(db); err != nil {
			t.Fatal(err)
		}
	}
	var installed int64
	if err := db.Raw("SELECT count(*) FROM pg_extension WHERE extname IN ('unaccent', 'pg_trgm')").Scan(&installed).Error; err != nil || installed != 2 {
		t.Fatalf("required extensions=%d err=%v", installed, err)
	}
	for _, input := range []string{"  GÒ\t CÔNG  ", "Đường về Đà Nẵng", norm.NFD.String("Gò Công"), "Bến\u00a0\u2003Thành", "\t\n\u202f"} {
		var actual string
		if err := db.Raw("SELECT road2d_search_text(?)", input).Scan(&actual).Error; err != nil || actual != search.Normalize(input) {
			t.Fatalf("DB normalization of %q = %q want %q: %v", input, actual, search.Normalize(input), err)
		}
	}
	var similarity float32
	if err := db.Raw("SELECT road2d_search_similarity(?, ?)", "Nguyễn Hoàng Minh", "nguyen hoang min").Scan(&similarity).Error; err != nil || similarity < 0.3 {
		t.Fatalf("accent-insensitive trigram similarity = %v: %v", similarity, err)
	}
	for _, tc := range []struct {
		field, query string
		want         bool
	}{
		{"Hành trình GÒ CÔNG", "  go  cong ", true},
		{"Gò Công", norm.NFD.String("gò công"), true},
		{"Tuyến 100%_\\ Đà Nẵng", "%_\\", true},
		{"Tuyến 100abc Đà Nẵng", "%_\\", false},
		{"Tuyến bình thường", "%", false},
		{"Tuyến bình thường", "_", false},
		{"Gò Công", "Go Cnog", false},
	} {
		var actual bool
		if err := db.Raw(`SELECT road2d_search_text(?) LIKE road2d_search_pattern(?) ESCAPE '\'`, tc.field, tc.query).Scan(&actual).Error; err != nil || actual != tc.want {
			t.Fatalf("field=%q q=%q got=%v want=%v err=%v", tc.field, tc.query, actual, tc.want, err)
		}
	}
}

func TestRequiredSearchExtensionErrorsStopMigration(t *testing.T) {
	for _, extension := range []string{"unaccent", "pg_trgm"} {
		t.Run(extension, func(t *testing.T) {
			db := testutil.Postgres(t)
			injected := errors.New("extension installation denied")
			const callback = "search_test_required_extension_failure"
			if err := db.Callback().Raw().Before("gorm:raw").Register(callback, func(tx *gorm.DB) {
				if strings.Contains(tx.Statement.SQL.String(), "CREATE EXTENSION IF NOT EXISTS "+extension) {
					tx.AddError(injected)
				}
			}); err != nil {
				t.Fatal(err)
			}
			defer db.Callback().Raw().Remove(callback)
			err := version.Apply(db)
			if !errors.Is(err, injected) || !strings.Contains(err.Error(), "V22_RequireSearchExtensions") || !strings.Contains(err.Error(), extension) {
				t.Fatalf("required extension error swallowed: %v", err)
			}
		})
	}
}

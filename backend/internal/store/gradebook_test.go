package store

import (
	"math"
	"testing"
)

func TestFinalizeGradebookAveragesUsesSubmittedAssignments(t *testing.T) {
	book := &ProgramGradebook{
		SubmittedCells: 5,
		Rows: []*GradebookRow{
			{DoneCount: 3, normalizedScoreTotal: 18},
			{DoneCount: 2, normalizedScoreTotal: 14},
			{DoneCount: 0, TotalScore: 0},
		},
	}

	finalizeGradebookAverages(book)

	if book.Rows[0].AverageScore != 6 {
		t.Errorf("first student average = %v, want 6/10", book.Rows[0].AverageScore)
	}
	if book.Rows[1].AverageScore != 7 {
		t.Errorf("second student average = %v, want 7/10", book.Rows[1].AverageScore)
	}
	if book.Rows[2].AverageScore != 0 {
		t.Errorf("student with no submissions average = %v, want 0", book.Rows[2].AverageScore)
	}
	if math.Abs(book.AverageScore-6.4) > 1e-9 {
		t.Errorf("class average = %v, want 6.4/10 (32 normalized points / 5 submitted assignments)", book.AverageScore)
	}
}

func TestFinalizeGradebookAveragesHandlesNoSubmissions(t *testing.T) {
	book := &ProgramGradebook{Rows: []*GradebookRow{{}}}
	finalizeGradebookAverages(book)
	if book.AverageScore != 0 || book.Rows[0].AverageScore != 0 {
		t.Fatalf("averages for empty gradebook = (%v, %v), want (0, 0)",
			book.AverageScore, book.Rows[0].AverageScore)
	}
}

func TestScoreOnTenNormalizesDifferentAssignmentScales(t *testing.T) {
	tests := []struct {
		name     string
		score    float64
		maxScore float64
		want     float64
	}{
		{"ten point assignment", 7, 10, 7},
		{"twenty point assignment", 12, 20, 6},
		{"clamp above maximum", 12, 10, 10},
		{"clamp below zero", -1, 10, 0},
		{"zero maximum", 5, 0, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := scoreOnTen(test.score, test.maxScore); got != test.want {
				t.Errorf("scoreOnTen(%v, %v) = %v, want %v", test.score, test.maxScore, got, test.want)
			}
		})
	}
}

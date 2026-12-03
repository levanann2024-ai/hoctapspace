package main

import (
	"testing"

	"github.com/google/uuid"
)

func TestBuildSubmissionPlanBalancesAssignmentsAndPreservesExistingCells(t *testing.T) {
	students := make([]uuid.UUID, demoStudentCount)
	for i := range students {
		students[i] = uuid.New()
	}
	assignments := make([]demoAssignment, 11)
	for i := range assignments {
		assignments[i].id = uuid.New()
	}
	occupied := map[submissionCell]bool{
		{assignmentID: assignments[0].id, studentID: students[0]}: true,
	}

	target := 156
	plan := buildSubmissionPlan(students, assignments, occupied, target)
	if len(plan) != target {
		t.Fatalf("got %d planned submissions, want %d", len(plan), target)
	}

	assignmentCounts := make([]int, len(assignments))
	seen := map[submissionCell]bool{}
	uniqueStudents := map[uuid.UUID]bool{}
	for _, submission := range plan {
		cell := submissionCell{assignmentID: submission.assignmentID, studentID: submission.studentID}
		if seen[cell] || occupied[cell] {
			t.Fatalf("planned duplicate or previously submitted cell: %+v", cell)
		}
		seen[cell] = true
		uniqueStudents[submission.studentID] = true
		assignmentCounts[submission.assignmentIndex]++
	}
	for i, count := range assignmentCounts {
		if count < 14 || count > 15 {
			t.Errorf("assignment %d has %d planned submissions, want 14 or 15", i, count)
		}
	}
	if len(uniqueStudents) < 100 {
		t.Errorf("planned submissions cover only %d students; want broad distribution", len(uniqueStudents))
	}
}

func TestDemoTargetsTotal623(t *testing.T) {
	total := 0
	for _, target := range demoSubmissionTargets {
		total += target
	}
	if total != demoTotalCount {
		t.Fatalf("submission targets total %d, want %d", total, demoTotalCount)
	}
}

func TestDemoLessonContentCoversRemainingSubjects(t *testing.T) {
	for _, subject := range demoSubjects[1:] {
		t.Run(subject.title, func(t *testing.T) {
			chapter, lessons, err := demoLessonContent(subject)
			if err != nil {
				t.Fatalf("demoLessonContent() error = %v", err)
			}
			if chapter == "" {
				t.Fatal("demo chapter title is empty")
			}
			if len(lessons) != 3 {
				t.Fatalf("got %d demo lessons, want 3", len(lessons))
			}
			for _, lesson := range lessons {
				if lesson.slug == "" || lesson.title == "" || lesson.body == "" {
					t.Errorf("incomplete lesson content: %+v", lesson)
				}
			}
		})
	}
}

func TestMatchesExistingSubjectNamesAndCodes(t *testing.T) {
	tests := []struct {
		subject demoSubject
		code    string
		title   string
	}{
		{demoSubjects[0], "TOAN-10", "Toán lớp 10"},
		{demoSubjects[1], "LY10", "Lý lớp 10"},
		{demoSubjects[1], "VATLY10", "Vật lí lớp 10"},
		{demoSubjects[2], "HOA10", "Hóa lớp 10"},
		{demoSubjects[2], "HOAHOC", "Hóa học lớp 10"},
		{demoSubjects[3], "NGUVAN", "Ngữ văn lớp 10"},
	}
	for _, test := range tests {
		if !matchesSubject(test.code, test.title, test.subject) {
			t.Errorf("%s did not match %q / %q", test.subject.title, test.code, test.title)
		}
	}
	if matchesSubject("DEMO-DASHBOARD-TOAN", "[DEMO] Dashboard - Toán", demoSubjects[0]) {
		t.Error("legacy demo course must not match an existing subject")
	}
	if matchesSubject("QLHS", "Quản lý học sinh", demoSubjects[2]) {
		t.Error("a title containing 'quản lý' must not match Vật lý")
	}
	if matchesSubject("KHTN", "Khoa học tự nhiên", demoSubjects[3]) {
		t.Error("a title containing 'khoa học' must not match Hóa học")
	}
}

func TestSelectFourProgramsAllowsMissingAssignmentsAndDistinctTeachers(t *testing.T) {
	teachers := []uuid.UUID{uuid.New(), uuid.New(), uuid.New(), uuid.New()}
	candidates := []programCandidate{
		{id: uuid.New(), ownerID: teachers[0], code: "TOAN", title: "Toán", studentCount: 200, assignmentCount: 11},
		{id: uuid.New(), ownerID: teachers[1], code: "VATLY", title: "Vật lý", studentCount: 180, assignmentCount: 9},
		{id: uuid.New(), ownerID: teachers[2], code: "HOAHOC", title: "Hóa học", studentCount: 160, assignmentCount: 8},
		{id: uuid.New(), ownerID: teachers[3], code: "NGUVAN", title: "Ngữ văn", studentCount: 150, assignmentCount: 0},
	}

	selected, err := selectFourPrograms(candidates)
	if err != nil {
		t.Fatalf("selectFourPrograms() error = %v", err)
	}
	if len(selected) != len(demoSubjects) {
		t.Fatalf("selected %d programs, want %d", len(selected), len(demoSubjects))
	}
	for i, program := range selected {
		if program.candidate.ownerID != teachers[i] {
			t.Errorf("%s selected teacher %s, want %s", program.subject.title, program.candidate.ownerID, teachers[i])
		}
	}
}

func TestValidateLocalTarget(t *testing.T) {
	tests := []struct {
		name        string
		appEnv      string
		databaseURL string
		wantErr     bool
	}{
		{"development loopback", "development", "postgres://user:pass@localhost:5432/db", false},
		{"local ipv4", "local", "postgres://user:pass@127.0.0.1:5432/db", false},
		{"production refused", "production", "postgres://user:pass@localhost:5432/db", true},
		{"remote database refused", "development", "postgres://user:pass@example.com:5432/db", true},
		{"invalid URL refused", "development", "not-a-dsn", true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateLocalTarget(test.appEnv, test.databaseURL)
			if (err != nil) != test.wantErr {
				t.Fatalf("validateLocalTarget() error = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}

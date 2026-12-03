package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"math/rand"
	"net"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/text/unicode/norm"

	"github.com/manhnv/elearning/backend/internal/config"
	"github.com/manhnv/elearning/backend/internal/database"
	"github.com/manhnv/elearning/backend/internal/models"
)

const (
	demoStudentCount = 200
	demoTotalCount   = 623
	demoFeedbackMark = "[DEMO: seed-demo]"
)

var demoSubjects = []demoSubject{
	{
		title: "Toán", titleAliases: []string{"toan"}, codeAliases: []string{"toan"},
	},
	{
		title: "Lý", titleAliases: []string{"vat ly", "vat li", "ly"}, codeAliases: []string{"vatly", "vatli", "ly"},
	},
	{
		title: "Hóa", titleAliases: []string{"hoa hoc", "hoa"}, codeAliases: []string{"hoahoc", "hoa"},
	},
	{
		title: "Văn", titleAliases: []string{"ngu van", "van"}, codeAliases: []string{"nguvan", "van"},
	},
}

var demoSubmissionTargets = []int{156, 156, 156, 155}

type demoSubject struct {
	title        string
	titleAliases []string
	codeAliases  []string
}

type programCandidate struct {
	id              uuid.UUID
	ownerID         uuid.UUID
	code            string
	title           string
	updatedAt       time.Time
	studentCount    int
	assignmentCount int
}

type demoAssignment struct {
	id        uuid.UUID
	title     string
	position  int
	passScore float64
	questions []*models.Question
}

type submissionCell struct {
	assignmentID uuid.UUID
	studentID    uuid.UUID
}

type plannedSubmission struct {
	assignmentID    uuid.UUID
	studentID       uuid.UUID
	assignmentIndex int
	studentIndex    int
}

type demoAnswer struct {
	questionID        uuid.UUID
	selectedOptionIDs []uuid.UUID
	essayText         string
	isCorrect         *bool
	score             float64
	comment           string
}

type demoProgram struct {
	candidate   programCandidate
	subject     demoSubject
	assignments []demoAssignment
	plan        []plannedSubmission
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if err := validateLocalTarget(cfg.Env, cfg.DatabaseURL); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	pool, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	total, err := seedDemoData(ctx, pool)
	if err != nil {
		return fmt.Errorf("seed dữ liệu demo thất bại: %w", err)
	}
	log.Printf("Đã tạo %d bài nộp demo cho 4 lớp hiện có.", total)
	return nil
}

func validateLocalTarget(appEnv, databaseURL string) error {
	if appEnv != "development" && appEnv != "local" {
		return fmt.Errorf("từ chối seed: APP_ENV phải là development hoặc local (hiện tại: %q)", appEnv)
	}

	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return fmt.Errorf("DATABASE_URL không hợp lệ: %w", err)
	}
	host := strings.TrimSuffix(strings.ToLower(cfg.ConnConfig.Host), ".")
	ip := net.ParseIP(host)
	if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return fmt.Errorf("từ chối seed: chỉ cho phép PostgreSQL trên loopback (localhost/127.0.0.1/::1)")
	}
	return nil
}

func seedDemoData(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	deletedUsers, err := removeMarkedDemoStudents(ctx, tx)
	if err != nil {
		return 0, err
	}
	if err := removeLegacyDemoPrograms(ctx, tx); err != nil {
		return 0, err
	}

	candidates, err := listProgramCandidates(ctx, tx)
	if err != nil {
		return 0, err
	}
	programs, err := selectFourPrograms(candidates)
	if err != nil {
		return 0, err
	}

	students, err := listRealStudents(ctx, tx, programs[0].candidate.id)
	if err != nil {
		return 0, err
	}
	if len(students) != demoStudentCount {
		return 0, fmt.Errorf("lớp Toán cần có ít nhất %d học sinh đang ghi danh có tên thật; chỉ tìm thấy %d",
			demoStudentCount, len(students))
	}

	plannedTotal := 0
	for index := range programs {
		program := &programs[index]
		if err := ensureStudentEnrollments(ctx, tx, program.candidate.id, students); err != nil {
			return 0, fmt.Errorf("ghi danh học sinh vào %s: %w", program.candidate.title, err)
		}
		if index > 0 {
			if err := ensureDemoLessons(ctx, tx, program.candidate.id, program.subject); err != nil {
				return 0, fmt.Errorf("tạo bài giảng demo cho %s: %w", program.candidate.title, err)
			}
			if err := ensureDemoQuestionTypes(ctx, tx, program.candidate.id, program.subject); err != nil {
				return 0, fmt.Errorf("tạo bài tập demo cho %s: %w", program.candidate.title, err)
			}
		}
		assignments, err := ensureDemoAssignments(ctx, tx, program.candidate.id, program.candidate.title)
		if err != nil {
			return 0, fmt.Errorf("chuẩn bị bài tập cho %s: %w", program.candidate.title, err)
		}
		program.assignments = assignments

		if err := removePriorDemoSubmissions(ctx, tx, program.candidate.id); err != nil {
			return 0, fmt.Errorf("dọn bài nộp demo cũ trong %s: %w", program.candidate.title, err)
		}
		occupied, err := listSubmittedCells(ctx, tx, assignments)
		if err != nil {
			return 0, err
		}
		program.plan = buildSubmissionPlan(students, assignments, occupied, demoSubmissionTargets[index])
		if len(program.plan) != demoSubmissionTargets[index] {
			return 0, fmt.Errorf("lớp %q chỉ còn %d ô học sinh/bài tập trống; cần %d",
				program.candidate.title, len(program.plan), demoSubmissionTargets[index])
		}
		plannedTotal += len(program.plan)
	}
	if plannedTotal != demoTotalCount {
		return 0, fmt.Errorf("đã chuẩn bị %d bài nộp demo; cần %d", plannedTotal, demoTotalCount)
	}

	baseTime := time.Now().UTC().Truncate(time.Minute)
	for programIndex := range programs {
		program := &programs[programIndex]
		for _, planned := range program.plan {
			assignment := program.assignments[planned.assignmentIndex]
			answers, autoScore, manualScore, maxScore, err := makeDemoAnswers(
				assignment, planned.studentIndex+planned.assignmentIndex*7,
			)
			if err != nil {
				return 0, fmt.Errorf("%s / %s: %w", program.subject.title, assignment.title, err)
			}
			submittedAt := baseTime.AddDate(0, 0, -((planned.studentIndex*7 + planned.assignmentIndex*3) % 30))
			submittedAt = submittedAt.Add(time.Duration(planned.studentIndex%24) * time.Hour / 24)
			if err := insertDemoSubmission(ctx, tx, planned, answers, autoScore, manualScore, maxScore, submittedAt); err != nil {
				return 0, fmt.Errorf("%s / %s: %w", program.candidate.title, assignment.title, err)
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	log.Printf("Đã dọn %d tài khoản học sinh demo được đánh dấu.", deletedUsers)
	for _, program := range programs {
		if program.subject.title == "Toán" {
			continue
		}
		log.Printf(
			"Nội dung demo môn %s đã được nạp vào lớp %q (mã %s): 1 chương, 3 bài giảng, 2 bài tập mẫu (Điền khuyết/Tự luận).",
			program.subject.title, program.candidate.title, program.candidate.code,
		)
	}
	return plannedTotal, nil
}

func removeMarkedDemoStudents(ctx context.Context, tx pgx.Tx) (int64, error) {
	tag, err := tx.Exec(ctx, `
		DELETE FROM users
		WHERE role = 'student'
		  AND (email ILIKE '%@demo.invalid%'
		       OR left(lower(full_name), 6) = '[demo]')`)
	if err != nil {
		return 0, fmt.Errorf("xóa tài khoản học sinh demo: %w", err)
	}
	return tag.RowsAffected(), nil
}

func removeLegacyDemoPrograms(ctx context.Context, tx pgx.Tx) error {
	legacy := []struct {
		code  string
		title string
	}{
		{"DEMO-DASHBOARD-TOAN", "[DEMO] Dashboard - Toán"},
		{"DEMO-DASHBOARD-NGUVAN", "[DEMO] Dashboard - Ngữ văn"},
		{"DEMO-DASHBOARD-VATLY", "[DEMO] Dashboard - Vật lý"},
		{"DEMO-DASHBOARD-HOAHOC", "[DEMO] Dashboard - Hóa học"},
	}
	for _, course := range legacy {
		var id uuid.UUID
		var title string
		err := tx.QueryRow(ctx, `
			SELECT id, title FROM programs WHERE lower(code) = lower($1)`, course.code).
			Scan(&id, &title)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return fmt.Errorf("kiểm tra chương trình demo cũ %s: %w", course.code, err)
		}
		if title != course.title {
			return fmt.Errorf("mã %s không khớp tên lớp demo dự kiến; giữ nguyên", course.code)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM programs WHERE id = $1`, id); err != nil {
			return fmt.Errorf("xóa chương trình demo cũ %s: %w", course.code, err)
		}
	}
	return nil
}

func listProgramCandidates(ctx context.Context, tx pgx.Tx) ([]programCandidate, error) {
	rows, err := tx.Query(ctx, `
		SELECT p.id, p.code, p.title,
		       COALESCE(
		         (SELECT e.user_id FROM enrollments e
		          WHERE e.program_id = p.id AND e.role = 'trainer'
		          ORDER BY e.enrolled_at LIMIT 1),
		         p.created_by
		       ) AS teacher_id,
		       p.updated_at,
		       (SELECT count(*) FROM enrollments e
		        WHERE e.program_id = p.id AND e.role = 'student'),
		       (SELECT count(*) FROM nodes n
		        JOIN assignments a ON a.node_id = n.id
		        WHERE n.program_id = p.id AND n.kind = 'assignment')
		FROM programs p
		ORDER BY p.updated_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("quét chương trình hiện có: %w", err)
	}
	defer rows.Close()

	candidates := []programCandidate{}
	for rows.Next() {
		var candidate programCandidate
		var teacherID pgtype.UUID
		if err := rows.Scan(&candidate.id, &candidate.code, &candidate.title, &teacherID,
			&candidate.updatedAt, &candidate.studentCount, &candidate.assignmentCount); err != nil {
			return nil, fmt.Errorf("đọc chương trình hiện có: %w", err)
		}
		if teacherID.Valid {
			candidate.ownerID = uuid.UUID(teacherID.Bytes)
		}
		candidates = append(candidates, candidate)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return candidates, nil
}

func selectFourPrograms(candidates []programCandidate) ([]demoProgram, error) {
	matchesBySubject := make([][]programCandidate, len(demoSubjects))
	subjectOrder := make([]int, len(demoSubjects))
	for subjectIndex, subject := range demoSubjects {
		subjectOrder[subjectIndex] = subjectIndex
		for _, candidate := range candidates {
			if candidate.ownerID == uuid.Nil {
				continue
			}
			if !matchesSubject(candidate.code, candidate.title, subject) {
				continue
			}
			matchesBySubject[subjectIndex] = append(matchesBySubject[subjectIndex], candidate)
		}
		sort.Slice(matchesBySubject[subjectIndex], func(i, j int) bool {
			matches := matchesBySubject[subjectIndex]
			if matches[i].studentCount != matches[j].studentCount {
				return matches[i].studentCount > matches[j].studentCount
			}
			if matches[i].assignmentCount != matches[j].assignmentCount {
				return matches[i].assignmentCount > matches[j].assignmentCount
			}
			if !matches[i].updatedAt.Equal(matches[j].updatedAt) {
				return matches[i].updatedAt.After(matches[j].updatedAt)
			}
			return matches[i].id.String() < matches[j].id.String()
		})
		if len(matchesBySubject[subjectIndex]) == 0 {
			return nil, fmt.Errorf("không tìm thấy lớp %s do giáo viên phụ trách", subject.title)
		}
	}
	sort.Slice(subjectOrder, func(i, j int) bool {
		return len(matchesBySubject[subjectOrder[i]]) < len(matchesBySubject[subjectOrder[j]])
	})

	chosen := make([]programCandidate, len(demoSubjects))
	usedOwners := map[uuid.UUID]bool{}
	usedPrograms := map[uuid.UUID]bool{}
	var choose func(int) bool
	choose = func(depth int) bool {
		if depth == len(subjectOrder) {
			return true
		}
		subjectIndex := subjectOrder[depth]
		for _, candidate := range matchesBySubject[subjectIndex] {
			if usedOwners[candidate.ownerID] || usedPrograms[candidate.id] {
				continue
			}
			usedOwners[candidate.ownerID] = true
			usedPrograms[candidate.id] = true
			chosen[subjectIndex] = candidate
			if choose(depth + 1) {
				return true
			}
			delete(usedOwners, candidate.ownerID)
			delete(usedPrograms, candidate.id)
		}
		return false
	}
	if !choose(0) {
		return nil, fmt.Errorf("không tìm được bốn lớp thuộc bốn giáo viên khác nhau")
	}

	selected := make([]demoProgram, len(demoSubjects))
	for subjectIndex, subject := range demoSubjects {
		selected[subjectIndex] = demoProgram{candidate: chosen[subjectIndex], subject: subject}
	}
	return selected, nil
}

func matchesSubject(code, title string, subject demoSubject) bool {
	normalizedTitle := normalizeSubject(title)
	normalizedCode := strings.ReplaceAll(normalizeSubject(code), " ", "")
	if strings.HasPrefix(normalizedTitle, "demo ") || strings.HasPrefix(normalizedCode, "demo") {
		return false
	}
	for _, alias := range subject.titleAliases {
		normalizedAlias := normalizeSubject(alias)
		if !containsPhrase(normalizedTitle, normalizedAlias) {
			continue
		}
		if normalizedAlias == "ly" || normalizedAlias == "van" || normalizedAlias == "hoa" {
			if normalizedTitle == normalizedAlias || strings.HasPrefix(normalizedTitle, normalizedAlias+" ") {
				return true
			}
		} else {
			return true
		}
	}
	for _, alias := range subject.codeAliases {
		if strings.HasPrefix(normalizedCode, strings.ReplaceAll(normalizeSubject(alias), " ", "")) {
			return true
		}
	}
	return false
}

func containsPhrase(value, phrase string) bool {
	return strings.Contains(" "+value+" ", " "+phrase+" ")
}

func normalizeSubject(value string) string {
	value = strings.ToLower(norm.NFD.String(value))
	var out strings.Builder
	for _, char := range value {
		if unicode.Is(unicode.Mn, char) {
			continue
		}
		if unicode.IsLetter(char) || unicode.IsDigit(char) {
			out.WriteRune(char)
		} else {
			out.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(out.String()), " ")
}

func listRealStudents(ctx context.Context, tx pgx.Tx, mathProgramID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `
		SELECT u.id FROM enrollments e
		JOIN users u ON u.id = e.user_id
		WHERE e.program_id = $1 AND e.role = 'student' AND u.role = 'student'
		  AND u.is_active AND btrim(u.full_name) <> ''
		  AND u.email NOT ILIKE '%@demo.invalid%'
		  AND left(lower(u.full_name), 6) <> '[demo]'
		ORDER BY u.id
		LIMIT $2`, mathProgramID, demoStudentCount)
	if err != nil {
		return nil, fmt.Errorf("tìm học sinh thật trong lớp Toán: %w", err)
	}
	defer rows.Close()

	students := make([]uuid.UUID, 0, demoStudentCount)
	for rows.Next() {
		var studentID uuid.UUID
		if err := rows.Scan(&studentID); err != nil {
			return nil, err
		}
		students = append(students, studentID)
	}
	return students, rows.Err()
}

func ensureStudentEnrollments(ctx context.Context, tx pgx.Tx, programID uuid.UUID, students []uuid.UUID) error {
	for _, studentID := range students {
		var role string
		err := tx.QueryRow(ctx, `
			INSERT INTO enrollments (program_id, user_id, role)
			VALUES ($1, $2, 'student')
			ON CONFLICT (program_id, user_id) DO UPDATE SET role = enrollments.role
			RETURNING role`, programID, studentID).Scan(&role)
		if err != nil {
			return err
		}
		if role != "student" {
			return fmt.Errorf("người học %s đã có vai trò %q trong chương trình", studentID, role)
		}
	}
	return nil
}

func ensureDemoLessons(ctx context.Context, tx pgx.Tx, programID uuid.UUID, subject demoSubject) error {
	chapterTitle, lessonSeeds, err := demoLessonContent(subject)
	if err != nil {
		return err
	}
	var chapterPosition int
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(max(position) + 1, 0)
		FROM nodes WHERE program_id = $1 AND parent_id IS NULL`, programID).Scan(&chapterPosition); err != nil {
		return fmt.Errorf("xác định vị trí chương demo: %w", err)
	}
	chapterID, err := ensureDemoNode(ctx, tx, programID, uuid.Nil, "folder",
		"demo-seed-chuong-1", chapterTitle, "[DEMO] Chương mẫu dùng để trình bày nội dung.", chapterPosition)
	if err != nil {
		return err
	}
	for index, lesson := range lessonSeeds {
		lessonID, err := ensureDemoNode(ctx, tx, programID, chapterID, "lesson",
			lesson.slug, lesson.title, "[DEMO] Bài giảng mẫu.", index+1)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO lessons (node_id, content_type, body)
			VALUES ($1, 'document', $2)
			ON CONFLICT (node_id) DO UPDATE
			SET content_type = EXCLUDED.content_type, body = EXCLUDED.body`,
			lessonID, lesson.body); err != nil {
			return fmt.Errorf("lưu bài giảng %s: %w", lesson.title, err)
		}
	}
	return nil
}

type demoLessonSeed struct {
	slug  string
	title string
	body  string
}

func demoLessonContent(subject demoSubject) (string, []demoLessonSeed, error) {
	switch subject.title {
	case "Lý":
		return "[DEMO] CHƯƠNG 1 - CHUYỂN ĐỘNG CƠ HỌC", []demoLessonSeed{
			{
				slug:  "demo-seed-quang-duong-van-toc",
				title: "[DEMO] Bài 1 - Quãng đường và vận tốc",
				body:  "[DEMO] Vận tốc trung bình được tính bằng v = s/t, trong đó s là quãng đường và t là thời gian. Trong hệ SI, quãng đường đo bằng mét (m), thời gian bằng giây (s) và vận tốc bằng mét trên giây (m/s).",
			},
			{
				slug:  "demo-seed-chuyen-dong-thang-deu",
				title: "[DEMO] Bài 2 - Chuyển động thẳng đều",
				body:  "[DEMO] Chuyển động thẳng đều có quỹ đạo là đường thẳng và vận tốc không đổi theo thời gian. Quãng đường đi được trong thời gian t là s = v.t; đồ thị quãng đường theo thời gian là đường thẳng.",
			},
			{
				slug:  "demo-seed-do-thi-quang-duong-thoi-gian",
				title: "[DEMO] Bài 3 - Đồ thị quãng đường và thời gian",
				body:  "[DEMO] Trên đồ thị quãng đường-thời gian, trục ngang biểu diễn thời gian và trục đứng biểu diễn quãng đường. Độ dốc của đường biểu diễn cho biết tốc độ chuyển động; đường càng dốc thì vật chuyển động càng nhanh.",
			},
		}, nil
	case "Hóa":
		return "[DEMO] CHƯƠNG 1 - CẤU TẠO NGUYÊN TỬ", []demoLessonSeed{
			{
				slug:  "demo-seed-cau-tao-nguyen-tu",
				title: "[DEMO] Bài 1 - Cấu tạo nguyên tử",
				body:  "[DEMO] Nguyên tử gồm hạt nhân mang điện tích dương và các electron mang điện tích âm chuyển động xung quanh. Hạt nhân gồm proton mang điện dương và neutron không mang điện. Nguyên tử trung hòa có số proton bằng số electron.",
			},
			{
				slug:  "demo-seed-nguyen-to-hoa-hoc",
				title: "[DEMO] Bài 2 - Nguyên tố hóa học",
				body:  "[DEMO] Nguyên tố hóa học là tập hợp các nguyên tử có cùng số proton trong hạt nhân. Số proton được gọi là số hiệu nguyên tử và là căn cứ xác định nguyên tố.",
			},
			{
				slug:  "demo-seed-dong-vi",
				title: "[DEMO] Bài 3 - Đồng vị",
				body:  "[DEMO] Các đồng vị của cùng một nguyên tố có cùng số proton nhưng khác số neutron. Vì vậy, chúng có cùng số hiệu nguyên tử nhưng khác số khối.",
			},
		}, nil
	case "Văn":
		return "[DEMO] CHƯƠNG 1 - ĐỌC HIỂU VÀ VIẾT", []demoLessonSeed{
			{
				slug:  "demo-seed-chu-de-thong-diep",
				title: "[DEMO] Bài 1 - Chủ đề và thông điệp",
				body:  "[DEMO] Khi đọc một văn bản, hãy xác định sự việc hoặc vấn đề trung tâm, chú ý chi tiết được lặp lại và cách nhân vật lựa chọn. Chủ đề là vấn đề chính được đặt ra; thông điệp là điều người đọc có thể suy ngẫm hoặc rút ra từ văn bản.",
			},
			{
				slug:  "demo-seed-viet-doan-nghi-luan",
				title: "[DEMO] Bài 2 - Viết đoạn văn nghị luận",
				body:  "[DEMO] Một đoạn văn nghị luận ngắn thường có câu nêu ý kiến, các lí lẽ và dẫn chứng phù hợp, sau đó khẳng định lại ý chính. Dùng từ nối để các câu liên kết mạch lạc và kiểm tra chính tả trước khi hoàn thành.",
			},
			{
				slug:  "demo-seed-lap-dan-y-truyen-ngan",
				title: "[DEMO] Bài 3 - Lập dàn ý truyện ngắn",
				body:  "[DEMO] Khi lập dàn ý truyện ngắn, xác định tình huống truyện, nhân vật và các sự việc chính. Sắp xếp sự việc theo trình tự hợp lí, chọn chi tiết tiêu biểu và dự kiến cách kết thúc phù hợp với chủ đề.",
			},
		}, nil
	default:
		return "", nil, fmt.Errorf("chưa có nội dung bài giảng mẫu cho môn %s", subject.title)
	}
}

func ensureDemoNode(ctx context.Context, tx pgx.Tx, programID, parentID uuid.UUID, kind, slug, title, description string, position int) (uuid.UUID, error) {
	var existingID uuid.UUID
	var existingKind, existingTitle string
	var existingParent pgtype.UUID
	err := tx.QueryRow(ctx, `
		SELECT id, kind, title, parent_id FROM nodes
		WHERE program_id = $1 AND slug = $2`, programID, slug).
		Scan(&existingID, &existingKind, &existingTitle, &existingParent)
	if err == nil {
		parentMatches := parentID == uuid.Nil && !existingParent.Valid
		if parentID != uuid.Nil && existingParent.Valid {
			parentMatches = uuid.UUID(existingParent.Bytes) == parentID
		}
		if existingKind != kind || existingTitle != title || !parentMatches {
			return uuid.Nil, fmt.Errorf("slug demo %q đã được dùng bởi nội dung khác", slug)
		}
		return existingID, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, err
	}

	var parent any
	if parentID != uuid.Nil {
		parent = parentID
	}
	var nodeID uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO nodes (program_id, parent_id, kind, slug, title, description, position, is_published)
		VALUES ($1, $2, $3, $4, $5, $6, $7, true)
		RETURNING id`, programID, parent, kind, slug, title, description, position).Scan(&nodeID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("tạo nội dung demo %s: %w", title, err)
	}
	return nodeID, nil
}

func ensureDemoQuestionTypes(ctx context.Context, tx pgx.Tx, programID uuid.UUID, subject demoSubject) error {
	for _, sample := range []struct {
		slug         string
		label        string
		questionType string
		prompt       string
	}{
		{
			slug: "demo-seed-fill-blank", label: "Điền khuyết",
			questionType: models.QuestionFillBlank,
			prompt:       "[DEMO] Hoàn thành câu trả lời mẫu.",
		},
		{
			slug: "demo-seed-essay", label: "Tự luận",
			questionType: models.QuestionEssay,
			prompt:       "[DEMO] Trình bày lời giải mẫu ngắn.",
		},
	} {
		title := fmt.Sprintf("[DEMO] %s - %s", sample.label, subject.title)
		var position int
		if err := tx.QueryRow(ctx, `
			SELECT COALESCE(max(position) + 1, 0)
			FROM nodes WHERE program_id = $1 AND parent_id IS NULL`, programID).Scan(&position); err != nil {
			return err
		}
		assignmentID, err := ensureDemoNode(ctx, tx, programID, uuid.Nil, "assignment",
			sample.slug, title, "[DEMO] Bài tập mẫu.", position)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO assignments (node_id, instructions, max_attempts)
			VALUES ($1, '[DEMO] Chỉ dùng để hiển thị và kiểm thử.', 0)
			ON CONFLICT (node_id) DO NOTHING`, assignmentID); err != nil {
			return fmt.Errorf("tạo cấu hình bài tập %s: %w", title, err)
		}

		var questionID uuid.UUID
		var existingQuestionType string
		err = tx.QueryRow(ctx, `
			SELECT id, type FROM questions WHERE assignment_id = $1 AND code = 'DEMO01'`, assignmentID).
			Scan(&questionID, &existingQuestionType)
		if errors.Is(err, pgx.ErrNoRows) {
			err = tx.QueryRow(ctx, `
				INSERT INTO questions (assignment_id, code, type, prompt, points, position, sample_answer, rubric)
				VALUES ($1, 'DEMO01', $2, $3, 10, 1, '[DEMO] Đáp án mẫu.',
				        '[DEMO] Tiêu chí minh họa.')
				RETURNING id`, assignmentID, sample.questionType, sample.prompt).Scan(&questionID)
		} else if err == nil && existingQuestionType != sample.questionType {
			return fmt.Errorf("câu hỏi demo %s đã có dạng %q, cần %q", title, existingQuestionType, sample.questionType)
		}
		if err != nil {
			return fmt.Errorf("tạo câu hỏi %s: %w", title, err)
		}
		if sample.questionType == models.QuestionFillBlank {
			if _, err := tx.Exec(ctx, `
				INSERT INTO question_options (question_id, content, is_correct, position)
				SELECT $1, '[DEMO] Đáp án mẫu', true, 1
				WHERE NOT EXISTS (
					SELECT 1 FROM question_options WHERE question_id = $1 AND is_correct
				)`, questionID); err != nil {
				return fmt.Errorf("tạo đáp án điền khuyết mẫu: %w", err)
			}
		}
	}
	return nil
}

func ensureDemoAssignments(ctx context.Context, tx pgx.Tx, programID uuid.UUID, programTitle string) ([]demoAssignment, error) {
	assignments, err := listDemoAssignments(ctx, tx, programID)
	if err != nil {
		return nil, err
	}
	if len(assignments) > 0 {
		return assignments, nil
	}
	if err := createSampleAssignments(ctx, tx, programID, programTitle); err != nil {
		return nil, err
	}
	return listDemoAssignments(ctx, tx, programID)
}

func createSampleAssignments(ctx context.Context, tx pgx.Tx, programID uuid.UUID, programTitle string) error {
	var firstPosition int
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(max(position) + 1, 0)
		FROM nodes WHERE program_id = $1 AND parent_id IS NULL`, programID).Scan(&firstPosition); err != nil {
		return fmt.Errorf("xác định vị trí bài tập mẫu: %w", err)
	}

	for index, sample := range []struct {
		slug         string
		title        string
		questionType string
		prompt       string
	}{
		{"demo-seed-fill-blank", "[DEMO] Điền khuyết - " + programTitle, models.QuestionFillBlank,
			"[DEMO] Hoàn thành câu trả lời mẫu."},
		{"demo-seed-essay", "[DEMO] Tự luận - " + programTitle, models.QuestionEssay,
			"[DEMO] Trình bày lời giải mẫu ngắn."},
	} {
		var assignmentID uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO nodes (program_id, kind, slug, title, description, position, is_published)
			VALUES ($1, 'assignment', $2, $3, '[DEMO] Bài tập mẫu.', $4, true)
			RETURNING id`, programID, sample.slug, sample.title, firstPosition+index).Scan(&assignmentID); err != nil {
			return fmt.Errorf("tạo bài tập mẫu %s: %w", sample.title, err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO assignments (node_id, instructions, max_attempts)
			VALUES ($1, '[DEMO] Chỉ dùng để hiển thị và kiểm thử.', 0)`, assignmentID); err != nil {
			return fmt.Errorf("tạo cấu hình bài tập mẫu %s: %w", sample.title, err)
		}
		var questionID uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO questions (assignment_id, code, type, prompt, points, position, sample_answer, rubric)
			VALUES ($1, 'DEMO01', $2, $3, 10, 1, '[DEMO] Đáp án mẫu.',
			        '[DEMO] Tiêu chí minh họa.')
			RETURNING id`, assignmentID, sample.questionType, sample.prompt).Scan(&questionID); err != nil {
			return fmt.Errorf("tạo câu hỏi mẫu %s: %w", sample.title, err)
		}
		if sample.questionType == models.QuestionFillBlank {
			if _, err := tx.Exec(ctx, `
				INSERT INTO question_options (question_id, content, is_correct, position)
				VALUES ($1, '[DEMO] Đáp án mẫu', true, 1)`, questionID); err != nil {
				return fmt.Errorf("tạo đáp án bài điền khuyết mẫu: %w", err)
			}
		}
	}
	return nil
}

func listDemoAssignments(ctx context.Context, tx pgx.Tx, programID uuid.UUID) ([]demoAssignment, error) {
	rows, err := tx.Query(ctx, `
		SELECT n.id, n.title, n.position, a.pass_score
		FROM nodes n
		JOIN assignments a ON a.node_id = n.id
		WHERE n.program_id = $1 AND n.kind = 'assignment'
		ORDER BY n.position, n.title, n.id`, programID)
	if err != nil {
		return nil, fmt.Errorf("liệt kê bài tập: %w", err)
	}
	assignments := []demoAssignment{}
	for rows.Next() {
		var assignment demoAssignment
		if err := rows.Scan(&assignment.id, &assignment.title, &assignment.position, &assignment.passScore); err != nil {
			rows.Close()
			return nil, fmt.Errorf("đọc bài tập: %w", err)
		}
		assignments = append(assignments, assignment)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	withQuestions := assignments[:0]
	for _, assignment := range assignments {
		questions, err := listAssignmentQuestions(ctx, tx, assignment.id)
		if err != nil {
			return nil, err
		}
		if len(questions) == 0 {
			continue
		}
		assignment.questions = questions
		withQuestions = append(withQuestions, assignment)
	}
	return withQuestions, nil
}

func listAssignmentQuestions(ctx context.Context, tx pgx.Tx, assignmentID uuid.UUID) ([]*models.Question, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, code, type, prompt, points, level, position, explanation, sample_answer, rubric
		FROM questions WHERE assignment_id = $1
		ORDER BY position, created_at`, assignmentID)
	if err != nil {
		return nil, fmt.Errorf("liệt kê câu hỏi bài tập %s: %w", assignmentID, err)
	}
	questions := []*models.Question{}
	byID := map[uuid.UUID]*models.Question{}
	for rows.Next() {
		var question models.Question
		if err := rows.Scan(&question.ID, &question.Code, &question.Type, &question.Prompt,
			&question.Points, &question.Level, &question.Position, &question.Explanation,
			&question.SampleAnswer, &question.Rubric); err != nil {
			rows.Close()
			return nil, fmt.Errorf("đọc câu hỏi bài tập %s: %w", assignmentID, err)
		}
		question.Options = []*models.QuestionOption{}
		questions = append(questions, &question)
		byID[question.ID] = &question
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(questions) == 0 {
		return questions, nil
	}

	optionRows, err := tx.Query(ctx, `
		SELECT o.id, o.question_id, o.content, o.is_correct, o.position
		FROM question_options o
		JOIN questions q ON q.id = o.question_id
		WHERE q.assignment_id = $1
		ORDER BY o.position, o.id`, assignmentID)
	if err != nil {
		return nil, fmt.Errorf("đọc đáp án bài tập %s: %w", assignmentID, err)
	}
	defer optionRows.Close()
	for optionRows.Next() {
		var questionID uuid.UUID
		var option models.QuestionOption
		if err := optionRows.Scan(&option.ID, &questionID, &option.Content, &option.IsCorrect, &option.Position); err != nil {
			return nil, fmt.Errorf("đọc đáp án bài tập %s: %w", assignmentID, err)
		}
		if question, ok := byID[questionID]; ok {
			question.Options = append(question.Options, &option)
		}
	}
	if err := optionRows.Err(); err != nil {
		return nil, err
	}
	return questions, nil
}

func removePriorDemoSubmissions(ctx context.Context, tx pgx.Tx, programID uuid.UUID) error {
	rows, err := tx.Query(ctx, `
		SELECT s.session_id
		FROM submissions s
		JOIN nodes n ON n.id = s.assignment_id
		WHERE n.program_id = $1 AND left(s.feedback, length($2)) = $2
		  AND s.session_id IS NOT NULL`, programID, demoFeedbackMark)
	if err != nil {
		return err
	}
	sessionIDs := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		sessionIDs = append(sessionIDs, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM submissions s USING nodes n
		WHERE n.id = s.assignment_id AND n.program_id = $1
		  AND left(s.feedback, length($2)) = $2`, programID, demoFeedbackMark); err != nil {
		return err
	}
	for _, sessionID := range sessionIDs {
		if _, err := tx.Exec(ctx, `
			DELETE FROM attempt_sessions a
			WHERE a.id = $1
			  AND NOT EXISTS (SELECT 1 FROM submissions s WHERE s.session_id = a.id)`, sessionID); err != nil {
			return err
		}
	}
	return nil
}

func listSubmittedCells(ctx context.Context, tx pgx.Tx, assignments []demoAssignment) (map[submissionCell]bool, error) {
	occupied := make(map[submissionCell]bool)
	for _, assignment := range assignments {
		rows, err := tx.Query(ctx, `SELECT user_id FROM submissions WHERE assignment_id = $1`, assignment.id)
		if err != nil {
			return nil, fmt.Errorf("kiểm tra bài nộp có sẵn của %s: %w", assignment.title, err)
		}
		for rows.Next() {
			var userID uuid.UUID
			if err := rows.Scan(&userID); err != nil {
				rows.Close()
				return nil, err
			}
			occupied[submissionCell{assignmentID: assignment.id, studentID: userID}] = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return occupied, nil
}

func buildSubmissionPlan(students []uuid.UUID, assignments []demoAssignment, occupied map[submissionCell]bool, target int) []plannedSubmission {
	if target <= 0 || len(students) == 0 || len(assignments) == 0 {
		return nil
	}

	random := rand.New(rand.NewSource(int64(len(students)*len(assignments) + target)))
	available := make([][]int, len(assignments))
	for assignmentIndex, assignment := range assignments {
		order := make([]int, len(students))
		for studentIndex := range students {
			order[studentIndex] = studentIndex
		}
		random.Shuffle(len(order), func(i, j int) {
			order[i], order[j] = order[j], order[i]
		})
		for _, studentIndex := range order {
			cell := submissionCell{assignmentID: assignment.id, studentID: students[studentIndex]}
			if !occupied[cell] {
				available[assignmentIndex] = append(available[assignmentIndex], studentIndex)
			}
		}
	}

	plan := make([]plannedSubmission, 0, target)
	next := make([]int, len(assignments))
	for len(plan) < target {
		added := false
		for assignmentIndex, assignment := range assignments {
			if next[assignmentIndex] >= len(available[assignmentIndex]) {
				continue
			}
			studentIndex := available[assignmentIndex][next[assignmentIndex]]
			next[assignmentIndex]++
			plan = append(plan, plannedSubmission{
				assignmentID:    assignment.id,
				studentID:       students[studentIndex],
				assignmentIndex: assignmentIndex,
				studentIndex:    studentIndex,
			})
			added = true
			if len(plan) == target {
				break
			}
		}
		if !added {
			break
		}
	}
	return plan
}

func makeDemoAnswers(assignment demoAssignment, seed int) ([]demoAnswer, float64, float64, float64, error) {
	answers := make([]demoAnswer, 0, len(assignment.questions))
	var autoScore, manualScore, maxScore float64
	for questionIndex, question := range assignment.questions {
		maxScore += question.Points
		answer, score, isEssay, err := makeDemoAnswer(question, seed+questionIndex)
		if err != nil {
			return nil, 0, 0, 0, err
		}
		answer.score = score
		answers = append(answers, answer)
		if isEssay {
			manualScore += score
		} else {
			autoScore += score
		}
	}
	return answers, roundScore(autoScore), roundScore(manualScore), roundScore(maxScore), nil
}

func makeDemoAnswer(question *models.Question, seed int) (demoAnswer, float64, bool, error) {
	answer := demoAnswer{
		questionID:        question.ID,
		selectedOptionIDs: []uuid.UUID{},
		comment:           demoFeedbackMark + " Câu trả lời minh họa.",
	}
	correctAttempt := seed%5 != 0
	switch question.Type {
	case models.QuestionEssay:
		score := question.Points * (0.6 + float64(seed%31)/100)
		answer.essayText = demoFeedbackMark + " Bài làm mẫu ngắn."
		return answer, roundScore(score), true, nil
	case models.QuestionFillBlank:
		for _, option := range question.Options {
			if option.IsCorrect {
				if correctAttempt {
					answer.essayText = option.Content
					answer.isCorrect = boolPointer(true)
					return answer, question.Points, false, nil
				}
				break
			}
		}
		answer.essayText = demoFeedbackMark + " Đáp án mẫu chưa chính xác."
		answer.isCorrect = boolPointer(false)
		return answer, 0, false, nil
	case models.QuestionTrueFalse:
		if len(question.Options) == 0 {
			answer.isCorrect = boolPointer(false)
			return answer, 0, false, nil
		}
		toggled := false
		matching := 0
		for _, option := range question.Options {
			selected := option.IsCorrect
			if !correctAttempt && !toggled {
				selected = !selected
				toggled = true
			}
			if selected {
				answer.selectedOptionIDs = append(answer.selectedOptionIDs, option.ID)
			}
			if selected == option.IsCorrect {
				matching++
			}
		}
		score := question.Points * float64(matching) / float64(len(question.Options))
		answer.isCorrect = boolPointer(score >= question.Points && question.Points > 0)
		return answer, roundScore(score), false, nil
	case models.QuestionSingleChoice, models.QuestionMultiChoice:
		correctOptions := []uuid.UUID{}
		incorrectOptions := []uuid.UUID{}
		for _, option := range question.Options {
			if option.IsCorrect {
				correctOptions = append(correctOptions, option.ID)
			} else {
				incorrectOptions = append(incorrectOptions, option.ID)
			}
		}
		if correctAttempt && len(correctOptions) > 0 {
			answer.selectedOptionIDs = correctOptions
			answer.isCorrect = boolPointer(true)
			return answer, question.Points, false, nil
		}
		if !correctAttempt && len(incorrectOptions) > 0 {
			answer.selectedOptionIDs = []uuid.UUID{incorrectOptions[seed%len(incorrectOptions)]}
		}
		answer.isCorrect = boolPointer(false)
		return answer, 0, false, nil
	default:
		return demoAnswer{}, 0, false, fmt.Errorf("dạng câu hỏi %q chưa được hỗ trợ", question.Type)
	}
}

func insertDemoSubmission(ctx context.Context, tx pgx.Tx, planned plannedSubmission, answers []demoAnswer, autoScore, manualScore, maxScore float64, submittedAt time.Time) error {
	startedAt := submittedAt.Add(-30 * time.Minute)
	var sessionID uuid.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO attempt_sessions (assignment_id, user_id, started_at, submitted_at)
		VALUES ($1, $2, $3, $4)
		RETURNING id`, planned.assignmentID, planned.studentID, startedAt, submittedAt).Scan(&sessionID); err != nil {
		return fmt.Errorf("tạo phiên làm bài demo: %w", err)
	}

	var submissionID uuid.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO submissions (
			assignment_id, user_id, attempt_no, status, auto_score, manual_score,
			max_score, feedback, graded_at, submitted_at, session_id
		)
		VALUES ($1, $2, 1, 'graded', $3, $4, $5, $6, $7, $7, $8)
		RETURNING id`,
		planned.assignmentID, planned.studentID, autoScore, manualScore, maxScore,
		demoFeedbackMark+" Điểm mẫu.", submittedAt, sessionID,
	).Scan(&submissionID); err != nil {
		return fmt.Errorf("tạo bài nộp demo: %w", err)
	}

	batch := &pgx.Batch{}
	for _, answer := range answers {
		batch.Queue(`
			INSERT INTO submission_answers (
				submission_id, question_id, selected_option_ids, essay_text, is_correct, score, comment
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			submissionID, answer.questionID, answer.selectedOptionIDs,
			answer.essayText, answer.isCorrect, answer.score, answer.comment)
	}
	results := tx.SendBatch(ctx, batch)
	for range answers {
		if _, err := results.Exec(); err != nil {
			_ = results.Close()
			return fmt.Errorf("tạo câu trả lời demo: %w", err)
		}
	}
	if err := results.Close(); err != nil {
		return fmt.Errorf("hoàn tất câu trả lời demo: %w", err)
	}
	return nil
}

func boolPointer(value bool) *bool { return &value }

func roundScore(value float64) float64 { return math.Round(value*100) / 100 }

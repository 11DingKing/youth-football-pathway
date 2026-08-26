package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
)

func TestAthleteValidateAndAge(t *testing.T) {
	now := time.Date(2026, 8, 24, 10, 0, 0, 0, time.UTC)
	valid := domain.Athlete{
		CenterID: 1, RegistrationNo: "BJ-001", FullName: "Lin Tao",
		BirthDate:  time.Date(2012, 9, 10, 0, 0, 0, 0, time.UTC),
		SchoolName: "Beijing School", GuardianName: "Lin Wei", Status: domain.AthletePending,
	}
	if err := valid.Validate(now); err != nil {
		t.Fatalf("valid athlete rejected: %v", err)
	}
	if age := valid.AgeAt(now); age != 13 {
		t.Fatalf("age before birthday = %d, want 13", age)
	}
	if age := valid.AgeAt(time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC)); age != 14 {
		t.Fatalf("age on birthday = %d, want 14", age)
	}

	tests := []struct {
		name   string
		mutate func(*domain.Athlete)
	}{
		{"missing center", func(a *domain.Athlete) { a.CenterID = 0 }},
		{"missing registration", func(a *domain.Athlete) { a.RegistrationNo = "" }},
		{"missing name", func(a *domain.Athlete) { a.FullName = " " }},
		{"future birth", func(a *domain.Athlete) { a.BirthDate = now.Add(time.Hour) }},
		{"missing school", func(a *domain.Athlete) { a.SchoolName = "" }},
		{"missing guardian", func(a *domain.Athlete) { a.GuardianName = "" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			candidate := valid
			test.mutate(&candidate)
			if err := candidate.Validate(now); !errors.Is(err, domain.ErrInvalid) {
				t.Fatalf("error = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestAthleteTransitions(t *testing.T) {
	tests := []struct {
		from domain.AthleteStatus
		to   domain.AthleteStatus
		want bool
	}{
		{domain.AthletePending, domain.AthleteActive, true},
		{domain.AthletePending, domain.AthleteSuspended, true},
		{domain.AthletePending, domain.AthleteGraduated, false},
		{domain.AthleteActive, domain.AthleteSuspended, true},
		{domain.AthleteActive, domain.AthleteGraduated, true},
		{domain.AthleteActive, domain.AthletePending, false},
		{domain.AthleteSuspended, domain.AthleteActive, true},
		{domain.AthleteSuspended, domain.AthleteGraduated, true},
		{domain.AthleteSuspended, domain.AthletePending, false},
		{domain.AthleteGraduated, domain.AthleteActive, false},
		{"unknown", domain.AthleteActive, false},
	}
	for _, test := range tests {
		athlete := domain.Athlete{Status: test.from}
		if got := athlete.CanTransition(test.to); got != test.want {
			t.Errorf("CanTransition(%s -> %s) = %v, want %v", test.from, test.to, got, test.want)
		}
	}
}

func TestEducationReviewValidation(t *testing.T) {
	valid := domain.EducationReview{AthleteID: 1, Term: "2026-autumn", Attendance: 92, Status: domain.EducationPending}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid review rejected: %v", err)
	}
	for _, attendance := range []int{0, 1, 80, 99, 100} {
		review := valid
		review.Attendance = attendance
		if err := review.Validate(); err != nil {
			t.Errorf("attendance %d rejected: %v", attendance, err)
		}
	}
	for _, attendance := range []int{-1, 101, 1000} {
		review := valid
		review.Attendance = attendance
		if err := review.Validate(); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("attendance %d error = %v, want ErrInvalid", attendance, err)
		}
	}
	missingAthlete := valid
	missingAthlete.AthleteID = 0
	if err := missingAthlete.Validate(); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("missing athlete error = %v", err)
	}
	missingTerm := valid
	missingTerm.Term = ""
	if err := missingTerm.Validate(); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("missing term error = %v", err)
	}
}

func TestPrincipalRoles(t *testing.T) {
	principal := domain.Principal{User: domain.User{Role: domain.RoleCoach}}
	if !principal.HasRole(domain.RoleDirector, domain.RoleCoach) {
		t.Fatal("coach should match allowed role set")
	}
	if principal.HasRole(domain.RoleDirector, domain.RoleDisciplineOfficer) {
		t.Fatal("coach should not match director or discipline officer")
	}
	for _, role := range []domain.Role{domain.RoleDirector, domain.RoleCoach, domain.RoleDisciplineOfficer} {
		if !role.Valid() {
			t.Errorf("role %q should be valid", role)
		}
	}
	if domain.Role("spectator").Valid() {
		t.Fatal("spectator should not be a business role")
	}
}

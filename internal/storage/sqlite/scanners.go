package sqlite

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
)

type scanner interface {
	Scan(...any) error
}

func scanUser(row scanner) (domain.User, error) {
	var user domain.User
	var role string
	var active int
	var created, updated string
	err := row.Scan(&user.ID, &user.CenterID, &user.Email, &user.DisplayName, &role,
		&user.PasswordHash, &active, &created, &updated)
	if err != nil {
		return domain.User{}, err
	}
	user.Role = domain.Role(role)
	user.Active = active == 1
	user.CreatedAt, err = parseStamp(created)
	if err != nil {
		return domain.User{}, err
	}
	user.UpdatedAt, err = parseStamp(updated)
	return user, err
}

func scanAthlete(row scanner) (domain.Athlete, error) {
	var athlete domain.Athlete
	var status, birth, created, updated string
	err := row.Scan(&athlete.ID, &athlete.CenterID, &athlete.RegistrationNo, &athlete.FullName,
		&birth, &athlete.SchoolName, &athlete.GuardianName, &status, &athlete.Version, &created, &updated)
	if err != nil {
		return domain.Athlete{}, err
	}
	athlete.Status = domain.AthleteStatus(status)
	athlete.BirthDate, err = parseStamp(birth)
	if err != nil {
		return domain.Athlete{}, err
	}
	athlete.CreatedAt, err = parseStamp(created)
	if err != nil {
		return domain.Athlete{}, err
	}
	athlete.UpdatedAt, err = parseStamp(updated)
	return athlete, err
}

func scanPlan(row scanner) (domain.TrainingPlan, error) {
	var plan domain.TrainingPlan
	var status, starts, ends, created, updated string
	err := row.Scan(&plan.ID, &plan.CenterID, &plan.CoachID, &plan.Title, &plan.AgeGroup,
		&plan.Venue, &starts, &ends, &plan.Capacity, &plan.Assigned, &status,
		&plan.Version, &created, &updated)
	if err != nil {
		return domain.TrainingPlan{}, err
	}
	plan.Status = domain.PlanStatus(status)
	var parseErr error
	if plan.StartsAt, parseErr = parseStamp(starts); parseErr != nil {
		return domain.TrainingPlan{}, parseErr
	}
	if plan.EndsAt, parseErr = parseStamp(ends); parseErr != nil {
		return domain.TrainingPlan{}, parseErr
	}
	if plan.CreatedAt, parseErr = parseStamp(created); parseErr != nil {
		return domain.TrainingPlan{}, parseErr
	}
	plan.UpdatedAt, parseErr = parseStamp(updated)
	return plan, parseErr
}

func scanCompetition(row scanner) (domain.Competition, error) {
	var competition domain.Competition
	var status, deadline, starts, created, updated string
	err := row.Scan(&competition.ID, &competition.HostCenterID, &competition.Name,
		&competition.AgeGroup, &deadline, &starts, &competition.TeamCapacity,
		&competition.Registered, &status, &competition.Version, &created, &updated)
	if err != nil {
		return domain.Competition{}, err
	}
	competition.Status = domain.CompetitionStatus(status)
	var parseErr error
	if competition.RegistrationAt, parseErr = parseStamp(deadline); parseErr != nil {
		return domain.Competition{}, parseErr
	}
	if competition.StartsAt, parseErr = parseStamp(starts); parseErr != nil {
		return domain.Competition{}, parseErr
	}
	if competition.CreatedAt, parseErr = parseStamp(created); parseErr != nil {
		return domain.Competition{}, parseErr
	}
	competition.UpdatedAt, parseErr = parseStamp(updated)
	return competition, parseErr
}

func scanCase(row scanner) (domain.DisciplineCase, error) {
	var item domain.DisciplineCase
	var competitionID, resolvedBy sql.NullInt64
	var status, created, updated string
	err := row.Scan(&item.ID, &item.CenterID, &item.AthleteID, &competitionID, &item.Reason,
		&status, &item.Resolution, &item.OpenedBy, &resolvedBy, &item.Version, &created, &updated)
	if err != nil {
		return domain.DisciplineCase{}, err
	}
	item.Status = domain.CaseStatus(status)
	if competitionID.Valid {
		value := competitionID.Int64
		item.CompetitionID = &value
	}
	if resolvedBy.Valid {
		value := resolvedBy.Int64
		item.ResolvedBy = &value
	}
	var parseErr error
	if item.CreatedAt, parseErr = parseStamp(created); parseErr != nil {
		return domain.DisciplineCase{}, parseErr
	}
	item.UpdatedAt, parseErr = parseStamp(updated)
	return item, parseErr
}

func mustRowsClose(rows *sql.Rows, prior error) error {
	closeErr := rows.Close()
	if prior != nil {
		return prior
	}
	if closeErr != nil {
		return fmt.Errorf("close rows: %w", closeErr)
	}
	return rows.Err()
}

func parseOptional(value sql.NullString) (*time.Time, error) {
	return nullableStamp(value)
}

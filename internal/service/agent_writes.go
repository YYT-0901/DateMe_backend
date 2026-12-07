package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type agentTxKey struct{}

func isAgentWrite(ctx context.Context) bool {
	return ctx.Value(agentTxKey{}) != nil
}

type AgentWriteResult struct {
	Operation string `json:"operation"`
	ID        string `json:"id,omitempty"`
	Timezone  string `json:"timezone,omitempty"`
}

type agentWriteOutcome struct {
	Result AgentWriteResult `json:"result"`
	Error  *Error           `json:"error,omitempty"`
}

type AgentWrite struct {
	OwnerID     string `gorm:"primaryKey"`
	Operation   string `gorm:"primaryKey"`
	KeyHash     string `gorm:"primaryKey"`
	RequestHash string
	Result      []byte
	CreatedAt   time.Time
}

func (s *Service) ApplyAgentWrite(ctx context.Context, user, operation, key string, c Command) (AgentWriteResult, bool, error) {
	payload, err := json.Marshal(c)
	if err != nil {
		return AgentWriteResult{}, false, err
	}
	entry := AgentWrite{OwnerID: user, Operation: operation, KeyHash: digest(key), RequestHash: digest(string(payload)), CreatedAt: s.Now()}
	var outcome agentWriteOutcome
	var replay bool
	collector := &eventCollector{}
	txCtx := context.WithValue(ctx, eventCollectorKey{}, collector)
	// READ COMMITTED keeps busy/availability reads current after the existing
	// service acquires its user locks, even when it has already read a booking.
	err = s.runTransaction(txCtx, func(tx *gorm.DB) error {
		collector.items = collector.items[:0]
		outcome, replay = agentWriteOutcome{Result: AgentWriteResult{Operation: operation}}, false
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&entry).Error; err != nil {
			return err
		}
		var existing AgentWrite
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&existing,
			&AgentWrite{OwnerID: user, Operation: operation, KeyHash: entry.KeyHash}).Error; err != nil {
			return err
		}
		if existing.RequestHash != entry.RequestHash {
			return &Error{"idempotency_conflict", 409}
		}
		if len(existing.Result) != 0 {
			replay = true
			return json.Unmarshal(existing.Result, &outcome)
		}
		// Record terminal business errors as well as successes. A savepoint
		// discards any partial business writes before a rejection is recorded.
		err := tx.Transaction(func(business *gorm.DB) error {
			bound := context.WithValue(txCtx, agentTxKey{}, business)
			return s.applyAgentOperation(bound, user, operation, entry.KeyHash, c, &outcome.Result)
		})
		if err != nil {
			collector.items = collector.items[:0]
			if !errors.As(err, &outcome.Error) || outcome.Error.Status >= 500 {
				return err
			}
			outcome.Result = AgentWriteResult{}
		}
		body, err := json.Marshal(outcome)
		if err != nil {
			return err
		}
		return tx.Model(&existing).Update("result", body).Error
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err == nil && outcome.Error == nil && !replay {
		s.flushEvents(collector.items)
	}
	if err == nil && outcome.Error != nil {
		err = outcome.Error
	}
	return outcome.Result, replay, err
}

func (s *Service) applyAgentOperation(ctx context.Context, user, op, keyHash string, c Command, result *AgentWriteResult) error {
	c.createdID = &result.ID
	result.ID = c.ID
	switch op {
	case "availability/default", "availability":
		var err error
		if op == "availability/default" {
			if c.DefaultAvailability == nil {
				return bad("invalid_request")
			}
			err = s.setDefaultAvailability(ctx, user, *c.DefaultAvailability)
		} else {
			err = s.setDateAvailability(ctx, user, c)
		}
		if err != nil {
			return err
		}
		var row User
		err = s.businessDB(ctx).Select("timezone").Take(&row, &User{ID: user}).Error
		result.Timezone = row.Timezone
		return err
	case "bookings":
		friend, err := isFriend(s.businessDB(ctx), user, c.Owner)
		if err != nil {
			return err
		}
		if !friend {
			return missing()
		}
		// Separate the browser and external idempotency namespaces.
		c.ClientKey = "agent:" + keyHash
	case "bookings/reply", "bookings/withdraw", "proposals":
		var row Booking
		target := c.ID
		if op == "proposals" {
			target = c.Booking
		}
		if err := s.businessDB(ctx).Select("id").Where("id = ? AND (owner_id = ? OR requester_id = ?)", target, user, user).Take(&row).Error; err != nil {
			return notFound(err)
		}
	case "proposals/reply":
		var row Proposal
		if err := s.businessDB(ctx).Select("id").Where("id = ? AND (from_id = ? OR to_id = ?)", c.ID, user, user).Take(&row).Error; err != nil {
			return notFound(err)
		}
	case "activities/visibility":
		a, err := findActivity(s.businessDB(ctx), c.ID)
		if err != nil {
			return err
		}
		if a.OwnerID != user {
			return missing()
		}
	case "notifications/read":
		if !c.All {
			var row Notice
			if err := s.businessDB(ctx).Select("id").Take(&row, &Notice{ID: c.ID, ToID: user}).Error; err != nil {
				return notFound(err)
			}
		}
	case "activities":
	default:
		return missing()
	}
	err := s.execute(ctx, user, op, c)
	var business *Error
	if errors.As(err, &business) {
		switch business.Code {
		case "time_conflict", "not_available", "activity_started", "proposal_pending", "duplicate_request":
			return &Error{business.Code, 409}
		case "friendship_required":
			return denied()
		}
	}
	return err
}

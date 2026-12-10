package service

import "time"

type Status string

const (
	Pending   Status = "pending"
	Confirmed Status = "confirmed"
	Rejected  Status = "rejected"
	Withdrawn Status = "withdrawn"
	Expired   Status = "expired"
	Cancelled Status = "cancelled"
	Approved  Status = "approved"
	Accepted  Status = "accepted"
)

type User struct {
	ID                  string `gorm:"primaryKey;size:32"`
	Email               string `gorm:"size:254;uniqueIndex"`
	Name                string
	PasswordHash        string
	Timezone            string
	DefaultPublicName   bool
	SystemNotifications bool
	EmailNotifications  bool
	CreatedAt           time.Time
}
type Session struct {
	ID        string `gorm:"primaryKey;size:64"`
	UserID    string
	CSRF      string
	ExpiresAt time.Time
}
type Verification struct {
	ID        string `gorm:"primaryKey;size:64"`
	Email     string
	Purpose   string
	CodeHash  string
	Attempts  int
	Consumed  bool
	ExpiresAt time.Time
	CreatedAt time.Time
}
type AuthBucket struct {
	ID          string `gorm:"primaryKey;size:64"`
	WindowStart time.Time
	LastAt      time.Time
	Count       int
}
type OAuthLogin struct {
	ID           string `gorm:"primaryKey;size:64"`
	BrowserHash  string
	Nonce        string
	PKCEVerifier string
	ClientMode   string
	AppChallenge string
	ExpiresAt    time.Time
	CreatedAt    time.Time
}
type OAuthIdentity struct {
	ID        string `gorm:"primaryKey;size:64"`
	UserID    string
	IssuerID  string
	CreatedAt time.Time
}
type OAuthRegistration struct {
	ID         string `gorm:"primaryKey;size:64"`
	IdentityID string
	IssuerID   string
	Email      string
	ExpiresAt  time.Time
}
type OAuthHandoff struct {
	ID           string `gorm:"primaryKey;size:64"`
	AppChallenge string
	Kind         string
	UserID       string
	IdentityID   string
	IssuerID     string
	Email        string
	ExpiresAt    time.Time
	CreatedAt    time.Time
}

func (OAuthLogin) TableName() string        { return "oauth_logins" }
func (OAuthIdentity) TableName() string     { return "oauth_identities" }
func (OAuthRegistration) TableName() string { return "oauth_registrations" }
func (OAuthHandoff) TableName() string      { return "oauth_handoffs" }

type Friendship struct {
	UserA     string `gorm:"primaryKey;size:32"`
	UserB     string `gorm:"primaryKey;size:32"`
	AliasA    string
	AliasB    string
	CreatedAt time.Time
}
type Invitation struct {
	ID        string `gorm:"primaryKey;size:32"`
	FromID    string
	ToID      string
	Status    Status
	ActiveKey *string
	CreatedAt time.Time
}
type Availability struct {
	ID       string `gorm:"primaryKey;size:32"`
	OwnerID  string
	StartsAt time.Time
	EndsAt   time.Time
}

// An empty Day identifies the daily default; other values are owner-local dates.
type AvailabilityRule struct {
	OwnerID     string `gorm:"primaryKey;size:32"`
	Day         string `gorm:"primaryKey;size:10"`
	Closed      bool
	StartMinute int
	EndMinute   int
}
type Activity struct {
	ID          string `gorm:"primaryKey;size:32"`
	BookingID   *string
	OwnerID     string
	RequesterID string
	Title       string
	Place       string
	Notes       string
	PublicName  string
	PublishName bool
	StartsAt    time.Time
	EndsAt      time.Time
	Revision    uint
	CreatedAt   time.Time
}
type ActivityGrant struct {
	ActivityID string `gorm:"primaryKey;size:32"`
	UserID     string `gorm:"primaryKey;size:32"`
}
type Booking struct {
	ID          string `gorm:"primaryKey;size:32"`
	OwnerID     string
	RequesterID string
	Title       string
	Place       string
	Notes       string
	StartsAt    time.Time
	EndsAt      time.Time
	Status      Status
	Reason      string
	ActiveKey   *string
	ClientKey   string
	RequestHash string
	CreatedAt   time.Time
}
type BookingVersion struct {
	ID         string `gorm:"primaryKey;size:32"`
	BookingID  string
	Number     uint
	PreviousID *string
	StartsAt   time.Time
	EndsAt     time.Time
	Title      string
	ApprovedBy string
	CreatedAt  time.Time
}
type Proposal struct {
	ID        string `gorm:"primaryKey;size:32"`
	BookingID string
	Kind      string
	FromID    string
	ToID      string
	Status    Status
	Base      uint
	StartsAt  *time.Time
	EndsAt    *time.Time
	Reason    string
	ActiveKey *string
	CreatedAt time.Time
}
type Notice struct {
	ID        string `gorm:"primaryKey;size:32"`
	ToID      string
	BookingID *string
	Title     string
	Body      string
	ReadAt    *time.Time
	MailID    *string
	CreatedAt time.Time
}
type MailTask struct {
	ID             string `gorm:"primaryKey;size:32"`
	ToEmail        string
	Subject        string
	Body           string
	Kind           string
	RefID          string
	ExpectedStatus Status
	State          string
	Attempts       int
	NextAt         time.Time
	LeaseUntil     *time.Time
	LastError      string
	CreatedAt      time.Time
}
type PushDevice struct {
	ID        string `gorm:"primaryKey;size:32"`
	UserID    string
	Platform  string
	TokenHash string `gorm:"uniqueIndex"`
	Token     string
	CreatedAt time.Time
	UpdatedAt time.Time
}
type PushTask struct {
	ID           string `gorm:"primaryKey;size:32"`
	UserID       string
	Event        string
	Title        string
	Body         string
	Route        string
	BookingID    *string
	InvitationID *string
	NoticeID     *string
	State        string
	Attempts     int
	NextAt       time.Time
	LeaseUntil   *time.Time
	LastError    string
	CreatedAt    time.Time
}

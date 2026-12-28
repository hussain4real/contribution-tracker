package commands

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"flag"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"app/enums"
	"app/mails"
	"app/models"
	"app/services"
	"app/whatsapp"
)

type OnboardNgoFamily struct {
	name          string
	dueDay        int
	adminName     string
	adminEmail    string
	adminWhatsApp string
	fsName        string
	fsEmail       string
	fsWhatsApp    string
	skipEmail     bool
	skipWhatsApp  bool
}

func (*OnboardNgoFamily) Name() string { return "ngo:onboard" }
func (*OnboardNgoFamily) Description() string {
	return "Onboard an NGO tenant with QAR 100 monthly dues and initial privileged users"
}

func (cmd *OnboardNgoFamily) Flags(flags *flag.FlagSet) {
	flags.StringVar(&cmd.name, "name", "", "NGO / organization name")
	flags.IntVar(&cmd.dueDay, "due-day", 28, "Monthly contribution due day (1-31)")
	flags.StringVar(&cmd.adminName, "admin-name", "", "Admin full name")
	flags.StringVar(&cmd.adminEmail, "admin-email", "", "Admin email address")
	flags.StringVar(&cmd.adminWhatsApp, "admin-whatsapp", "", "Admin WhatsApp number")
	flags.StringVar(&cmd.fsName, "financial-secretary-name", "", "Financial Secretary full name")
	flags.StringVar(&cmd.fsEmail, "financial-secretary-email", "", "Financial Secretary email address")
	flags.StringVar(&cmd.fsWhatsApp, "financial-secretary-whatsapp", "", "Financial Secretary WhatsApp number")
	flags.BoolVar(&cmd.skipEmail, "skip-email", false, "Create accounts without sending onboarding email")
	flags.BoolVar(&cmd.skipWhatsApp, "skip-whatsapp", false, "Create accounts without sending onboarding WhatsApp message")
}

func (cmd *OnboardNgoFamily) Run(ctx context.Context, c *console.Console) error {
	if strings.TrimSpace(cmd.name) == "" ||
		strings.TrimSpace(cmd.adminName) == "" || strings.TrimSpace(cmd.adminEmail) == "" ||
		strings.TrimSpace(cmd.fsName) == "" || strings.TrimSpace(cmd.fsEmail) == "" {
		c.Error("Could not onboard the NGO. --name, --admin-name, --admin-email, --financial-secretary-name, and --financial-secretary-email are required.")
		return console.Exit(1)
	}
	if cmd.dueDay < 1 || cmd.dueDay > 31 {
		c.Error("--due-day must be between 1 and 31.")
		return console.Exit(1)
	}

	adminPass := randomPassword()
	fsPass := randomPassword()
	adminHash, err := hash.Make(ctx, adminPass)
	if err != nil {
		return err
	}
	fsHash, err := hash.Make(ctx, fsPass)
	if err != nil {
		return err
	}

	var (
		family    models.Family
		category  models.FamilyCategory
		adminUser models.User
		fsUser    models.User
	)

	now := date.Now(ctx).UTC()
	err = db.Transaction(ctx, func(ctx context.Context) error {
		slug := slugifyName(cmd.name, now)
		family = models.Family{
			Name:     strings.TrimSpace(cmd.name),
			Slug:     slug,
			Currency: "QAR",
			DueDay:   int64(cmd.dueDay),
		}
		if err := model.Create(ctx, &family); err != nil {
			return err
		}

		category = models.FamilyCategory{
			FamilyID:      family.ID,
			Name:          "Standard Member",
			Slug:          "standard-member",
			MonthlyAmount: 100,
		}
		if err := model.Create(ctx, &category); err != nil {
			return err
		}

		famID := family.ID
		catID := category.ID
		adminWA := optStr(cmd.adminWhatsApp)
		fsWA := optStr(cmd.fsWhatsApp)

		adminUser = models.User{
			Name:                 strings.TrimSpace(cmd.adminName),
			Email:                strings.ToLower(strings.TrimSpace(cmd.adminEmail)),
			WhatsappPhone:        adminWA,
			Password:             adminHash,
			MustChangePasswordAt: &now,
			Role:                 enums.RoleAdmin,
			FamilyID:             &famID,
			CurrentFamilyID:      &famID,
			FamilyCategoryID:     &catID,
		}
		if err := model.Create(ctx, &adminUser); err != nil {
			return err
		}
		if err := model.Update(ctx, &family, db.Values{"created_by": adminUser.ID}); err != nil {
			return err
		}

		fsUser = models.User{
			Name:                 strings.TrimSpace(cmd.fsName),
			Email:                strings.ToLower(strings.TrimSpace(cmd.fsEmail)),
			WhatsappPhone:        fsWA,
			Password:             fsHash,
			MustChangePasswordAt: &now,
			Role:                 enums.RoleFinancialSecretary,
			FamilyID:             &famID,
			CurrentFamilyID:      &famID,
			FamilyCategoryID:     &catID,
		}
		if err := model.Create(ctx, &fsUser); err != nil {
			return err
		}

		for _, item := range []struct {
			u    models.User
			role enums.Role
		}{{adminUser, enums.RoleAdmin}, {fsUser, enums.RoleFinancialSecretary}} {
			name := item.u.Name
			m := models.FamilyMembership{
				FamilyID:         famID,
				UserID:           item.u.ID,
				DisplayNameValue: &name,
				Role:             item.role,
				FamilyCategoryID: &catID,
			}
			if err := model.Create(ctx, &m); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return err
	}

	loginURL := urls.To(ctx, "/login")
	if loginURL == "" {
		loginURL = "/login"
	}

	c.Infof("Created %s with %s at QAR %d/month.", family.Name, category.Name, category.MonthlyAmount)
	c.Linef("Admin: %s <%s>", adminUser.Name, adminUser.Email)
	c.Linef("Financial Secretary: %s <%s>", fsUser.Name, fsUser.Email)

	wa := services.From(ctx).WhatsApp
	if wa == nil {
		wa = whatsapp.NewClient()
	}
	for _, entry := range []struct {
		label string
		user  models.User
		pass  string
	}{
		{"admin", adminUser, adminPass},
		{"financial_secretary", fsUser, fsPass},
	} {
		if !cmd.skipEmail {
			if err := mail.To(&entry.user).Send(ctx, mails.NgoOnboardingCredentialsMail{
				User:              entry.user,
				Family:            family,
				RoleLabel:         entry.user.Role.Label(),
				TemporaryPassword: entry.pass,
				LoginURL:          loginURL,
			}); err != nil {
				c.Warnf("Email delivery [%s] failed: %v", entry.label, err)
			} else {
				c.Linef("Email delivery [%s]: sent", entry.label)
			}
		} else {
			c.Linef("Email delivery [%s]: skipped", entry.label)
		}

		if !cmd.skipWhatsApp && entry.user.WhatsappPhone != nil && *entry.user.WhatsappPhone != "" {
			res := wa.SendOnboardingNotice(ctx, *entry.user.WhatsappPhone, entry.user.Name, family.Name, entry.user.Role.Label(), entry.user.Email, loginURL)
			if res.Success {
				c.Linef("WhatsApp delivery [%s]: sent", entry.label)
			} else {
				c.Warnf("WhatsApp delivery [%s]: failed (%s)", entry.label, res.Error)
			}
		} else {
			c.Linef("WhatsApp delivery [%s]: skipped", entry.label)
		}
	}

	return nil
}

func randomPassword() string {
	b := make([]byte, 18)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func slugifyName(s string, now time.Time) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	dash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	res := strings.TrimRight(b.String(), "-")
	if res == "" {
		return "family-" + strconv.FormatInt(now.Unix(), 10)
	}
	return res
}

func optStr(s string) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return &s
}

var _ = fmt.Sprintf

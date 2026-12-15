package users

import (
	"context"
	"testing"

	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
)

func adminProfileCommandFromUser(user *userdomain.User) UpdateUserProfileCommand {
	return UpdateUserProfileCommand{
		OrganizationID: user.OrganizationID,
		UserID:         user.ID,
		DisplayName:    user.Profile.DisplayName,
		FirstName:      user.Profile.FirstName,
		LastName:       user.Profile.LastName,
		AvatarURL:      user.Profile.AvatarURL,
		Email:          user.Profile.Email,
		Phone:          user.Profile.Phone,
		CountryCode:    user.Profile.CountryCode,
		Region:         user.Profile.Region,
		Location:       user.Profile.Location,
		Birthday:       user.Profile.Birthday,
		Gender:         user.Profile.Gender,
		Bio:            user.Profile.Bio,
		Properties:     user.Profile.Properties,
	}
}

func TestUpdateUserProfile_PreservesUnchangedLegacyValues(t *testing.T) {
	user := selfProfileTestUser()
	user.Profile.CountryCode = "+86"
	user.Profile.Birthday = "1990-01-01"
	h := newSelfProfileHarness(user, nil)
	command := adminProfileCommandFromUser(user)
	command.Bio = "unrelated edit"

	if err := h.svc.UpdateUserProfile(context.Background(), command); err != nil {
		t.Fatalf("unrelated admin edit rejected by unchanged legacy country: %v", err)
	}
	if h.savedProfile == nil {
		t.Fatal("profile was not saved")
	}
	if h.savedProfile.CountryCode != "+86" || h.savedProfile.Birthday != "1990-01-01" {
		t.Fatalf("profile values changed: country=%q birthday=%q", h.savedProfile.CountryCode, h.savedProfile.Birthday)
	}
}

func TestUpdateUserProfile_RejectsInvalidBirthdayEvenIfProjectionMatches(t *testing.T) {
	user := selfProfileTestUser()
	user.Profile.Birthday = "not-a-date"
	h := newSelfProfileHarness(user, nil)
	command := adminProfileCommandFromUser(user)

	if err := h.svc.UpdateUserProfile(context.Background(), command); err == nil {
		t.Fatal("DATE birthday must always use canonical validation, even when a fake projection repeats it")
	}
	if h.savedProfile != nil {
		t.Fatal("validation failure must not write profile")
	}
}

func TestUpdateUserProfile_RejectsInvalidChangedValues(t *testing.T) {
	for _, mutate := range []func(*UpdateUserProfileCommand){
		func(command *UpdateUserProfileCommand) { command.CountryCode = "+999" },
		func(command *UpdateUserProfileCommand) { command.Birthday = "not-a-date" },
	} {
		user := selfProfileTestUser()
		user.Profile.CountryCode = "+86"
		user.Profile.Birthday = "1990-01-01"
		h := newSelfProfileHarness(user, nil)
		command := adminProfileCommandFromUser(user)
		mutate(&command)

		if err := h.svc.UpdateUserProfile(context.Background(), command); err == nil {
			t.Fatal("changed invalid profile value must be rejected")
		}
		if h.savedProfile != nil {
			t.Fatal("validation failure must not write profile")
		}
	}
}

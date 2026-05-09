package bot

import (
	"cmp"
	"embed"
	"encoding/csv"
	"errors"
	"github.com/bwmarrin/discordgo"
	"github.com/sirupsen/logrus"
	"slices"
)

const (
	LeaderRoleId       = "1476844268210360330"
	ParticipantRoleId  = "1476844187096973434"
	CoachRoleId        = "1476844336837558340"
	StaffRoleId        = "1444228859125043262"
	GuildId            = "1417766824178614274"
	PlayoffRoleId      = "1331080506808209445"
	NoRoleRoleId       = "1448945407177523300"
	TeamVcCategoryId   = "1448943890945146901"
	TeamTextCategoryId = "1448944529238528030"
)

var (
	ErrAlreadyHasRole = errors.New("already has role")
)

//go:embed data.csv
var dataCsv embed.FS

func Run() {
	data, err := dataCsv.Open("data.csv")
	logrus.SetLevel(logrus.DebugLevel)
	if err != nil {
		panic(err)
	}

	r := csv.NewReader(data)
	r.Comma = '\t'
	records, err := r.ReadAll()
	if err != nil {
		panic(err)
	}

	if len(records[0]) == 2 {
		generateTeams(records)
	} else if len(records[0]) == 8 {
		setRoleToMembers(records)
		setNoRoleToMembers()
	} else {
		logrus.Errorf("invalid data: %v", records)
	}
}

func setNoRoleToMembers() {
	members, err := session.GuildMembers(GuildId, "", 100)
	if err != nil {
		logrus.Errorf("cannot get members: %v", err)
		return
	}

	for _, v := range members {
		if v.Roles == nil || len(v.Roles) == 0 {
			err := session.GuildMemberRoleAdd(GuildId, v.User.ID, NoRoleRoleId)
			if err != nil {
				logrus.Errorf("cannot add role: %v, %v", err, v.User.Username)
			} else {
				logrus.Infof("added role: %v", v.User.Username)
			}
		}
	}
}

func setRoleToMembers(data [][]string) {
	roles, err := session.GuildRoles(GuildId)
	if err != nil {
		logrus.Errorf("cannot get roles: %v", err)
		return
	}
	members, err := session.GuildMembers(GuildId, "", 1000)
	if err != nil {
		logrus.Errorf("cannot get members: %v", err)
		return
	}
	membersMap := make(map[string]*discordgo.Member)

	for _, v := range members {
		membersMap[v.User.String()] = v
	}

	for _, v := range data[1:] {
		if len(v) != 8 {
			logrus.Errorf("invalid data: %v", v)
			continue
		}
		teamRole := v[2]
		teamFullName := v[0] + " - " + v[1]
		displayName := v[4]
		discordUserName := v[6]

		member, ok := membersMap[discordUserName]
		if !ok {
			logrus.Warnf("cannot find user: %v", discordUserName)
			continue
		}

		var role *discordgo.Role

		for _, r := range roles {
			if r.Name == teamFullName {
				role = r
				break
			}
		}

		if role == nil {
			logrus.Errorf("cannot find role: %v", teamFullName)
			return
		}

		err = updateMember(role.ID, member, teamRole, displayName)
		if err != nil {
			if errors.Is(err, ErrAlreadyHasRole) {
				logrus.Debugf("already has role: %v, skipping...", member.User.Username)
				continue
			}
			logrus.Errorf("cannot update member: %v, %v", err, member.User.Username)
			return
		} else {
			logrus.Infof("updated member: %v", member.User.Username)
		}
	}
}

func sameStringContains[T cmp.Ordered](a, b []T) bool {
	slices.Sort(a)
	slices.Sort(b)

	if len(a) != len(b) {
		return false
	}
	for i, v := range a {
		if v != b[i] {
			return false
		}
	}

	return true
}

func updateMember(teamRoleId string, member *discordgo.Member, role string, displayName string) error {
	roles := make([]string, 0)

	roles = append(roles, teamRoleId)

	switch role {
	case "Leader":
		roles = append(roles, LeaderRoleId)
		roles = append(roles, ParticipantRoleId)
	case "Leader&Coach":
		roles = append(roles, LeaderRoleId)
		roles = append(roles, ParticipantRoleId)
		roles = append(roles, CoachRoleId)
	case "Player&Coach":
		roles = append(roles, ParticipantRoleId)
		roles = append(roles, CoachRoleId)
	case "Coach":
		roles = append(roles, CoachRoleId)
	case "Player":
		roles = append(roles, ParticipantRoleId)
	default:
		return errors.New("unknown role: " + role)
	}

	roles = append(roles, PlayoffRoleId)

	if sameStringContains(member.Roles, roles) && displayName == member.Nick {
		return ErrAlreadyHasRole
	}

	params := &discordgo.GuildMemberParams{
		Nick:                       displayName,
		Roles:                      &roles,
		ChannelID:                  nil,
		Mute:                       nil,
		Deaf:                       nil,
		CommunicationDisabledUntil: nil,
	}
	_, err := session.GuildMemberEdit(GuildId, member.User.ID, params)
	if err != nil {
		logrus.Errorf("cannot update member: %v, %v", err, params)
	}
	return err
}

func generateTeams(data [][]string) {
	roles, err := session.GuildRoles(GuildId)
	if err != nil {
		logrus.Errorf("cannot get roles: %v", err)
		return
	}

	for _, v := range data {
		if len(v) != 2 {
			logrus.Errorf("invalid data: %v", v)
			continue
		}
		teamFullName := v[0] + " - " + v[1]

		var role *discordgo.Role
		for _, r := range roles {
			if r.Name == teamFullName {
				role = r
				break
			}
		}

		if role == nil {
			logrus.Warnf("cannot find role, creating: %v", teamFullName)

			roleParam := &discordgo.RoleParams{
				Name:        teamFullName,
				Color:       nil,
				Hoist:       nil,
				Permissions: nil,
				Mentionable: nil,
			}
			role, err = session.GuildRoleCreate(GuildId, roleParam)
			if err != nil {
				logrus.Errorf("cannot create role: %v", err)

				continue
			}
		}

		_, err = session.GuildChannelCreateComplex(GuildId, discordgo.GuildChannelCreateData{
			Name:             teamFullName,
			Type:             discordgo.ChannelTypeGuildVoice,
			Topic:            "",
			Bitrate:          0,
			UserLimit:        0,
			RateLimitPerUser: 0,
			Position:         0,
			PermissionOverwrites: []*discordgo.PermissionOverwrite{
				{
					ID:    role.ID,
					Type:  discordgo.PermissionOverwriteTypeRole,
					Allow: discordgo.PermissionViewChannel,
				},
				{
					ID:    StaffRoleId,
					Type:  discordgo.PermissionOverwriteTypeRole,
					Allow: discordgo.PermissionViewChannel,
				},
				{
					ID:   GuildId,
					Type: discordgo.PermissionOverwriteTypeRole,
					Deny: discordgo.PermissionViewChannel,
				},
			},
			ParentID: TeamVcCategoryId,
			NSFW:     false,
		})

		if err != nil {
			logrus.Errorf("cannot create channel: %v", err)
		}

		_, err = session.GuildChannelCreateComplex(GuildId, discordgo.GuildChannelCreateData{
			Name:             "連絡-" + v[0],
			Type:             discordgo.ChannelTypeGuildText,
			Topic:            "",
			Bitrate:          0,
			UserLimit:        0,
			RateLimitPerUser: 0,
			Position:         0,
			PermissionOverwrites: []*discordgo.PermissionOverwrite{
				{
					ID:    role.ID,
					Type:  discordgo.PermissionOverwriteTypeRole,
					Allow: discordgo.PermissionViewChannel,
				},
				{
					ID:    StaffRoleId,
					Type:  discordgo.PermissionOverwriteTypeRole,
					Allow: discordgo.PermissionViewChannel,
				},
				{
					ID:   GuildId,
					Type: discordgo.PermissionOverwriteTypeRole,
					Deny: discordgo.PermissionViewChannel,
				},
			},
			ParentID: TeamTextCategoryId,
			NSFW:     false,
		})

		if err != nil {
			logrus.Errorf("cannot create channel: %v", err)
			return
		}
	}
}

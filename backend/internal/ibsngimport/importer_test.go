package ibsngimport_test

import (
	"context"
	"strings"
	"testing"

	"github.com/ibs-next/backend/internal/ibsngimport"
	"github.com/ibs-next/backend/internal/store"
)

const sampleIBSngSQLDump = `
-- PostgreSQL database dump (real IBSng table layout)
COPY public.admins (admin_id, username, password, name, comment, deposit, due, creator_id) FROM stdin;
1	reseller1	secret123	Ali Reseller	Tehran agent	500000	0	0
\.

COPY public.ippool (ippool_id, ippool_name, ippool_comment) FROM stdin;
1	ibs-vpn-pool	Legacy VPN pool
\.

COPY public.ippool_ips (ippool_id, ip) FROM stdin;
1	10.50.0.10
1	10.50.0.250
\.

COPY public.ras (ras_id, ras_ip, ras_type, radius_secret, comment, ras_description, active) FROM stdin;
1	185.10.20.30	Mikrotik	mkSecret99	Main Router	MikroTik-Legacy-01	t
\.

COPY public.groups (group_id, group_name, comment, owner_id) FROM stdin;
10	3-Month-Unlimited	سه ماهه نامحدود	1
11	6-Month-50GB-Monthly	شش ماهه ۵۰ گیگ ماهانه	1
\.

COPY public.group_attrs (group_id, attr_name, attr_value) FROM stdin;
10	rel_exp_date	3
10	rel_exp_date_unit	Months
10	multi_login	2
10	ippool	ibs-vpn-pool
10	mikrotik_rate_limit	10M/20M
11	rel_exp_date	6
11	rel_exp_date_unit	Months
11	monthly_traffic	50GB
11	multi_login	2
\.

COPY public.users (user_id, owner_id, credit, group_id, creation_date) FROM stdin;
1001	1	120000	10	2025-01-10 10:00:00
1002	1	250000	11	2025-02-01 12:00:00
1003	1	0	10	2025-02-05 14:00:00
\.

COPY public.normal_users (user_id, normal_username, normal_password) FROM stdin;
1001	legacy_unlim	pass111
1002	legacy_monthly	pass222
1003	legacy_locked	pass333
\.

COPY public.user_attrs (user_id, attr_name, attr_value) FROM stdin;
1001	name	Reza Legacy
1001	phone	09121112233
1002	first_login	2026-12-01 08:00:00
1003	lock	Unpaid invoice
\.
`

func TestIBSngRestoreDryRunAndImport(t *testing.T) {
	ctx := context.Background()
	repo := store.NewMemoryStore("admin", "admin123")

	// 1. Dry-run preview
	dryRep, err := ibsngimport.RestoreFromReader(ctx, repo, strings.NewReader(sampleIBSngSQLDump), ibsngimport.Options{
		DryRun: true,
	})
	if err != nil {
		t.Fatalf("dry run failed: %v", err)
	}
	if dryRep.UsersFound != 3 || dryRep.GroupsFound != 2 || dryRep.RASFound != 1 || dryRep.AdminsFound != 1 {
		t.Fatalf("unexpected dry run counts: %+v", dryRep)
	}

	// 2. Full restore
	rep, err := ibsngimport.RestoreFromReader(ctx, repo, strings.NewReader(sampleIBSngSQLDump), ibsngimport.Options{
		DryRun:       false,
		ConflictMode: "overwrite",
	})
	if err != nil {
		t.Fatalf("restore failed: %v", err)
	}
	if rep.UsersImported != 3 || rep.GroupsImported < 1 || rep.RASImported != 1 || rep.AdminsImported != 1 {
		t.Fatalf("unexpected restore counts: %+v", rep)
	}

	// Verify restored monthly user + computed expiration (first_login + 6 months)
	u2, err := repo.GetUserByUsername(ctx, "legacy_monthly")
	if err != nil {
		t.Fatalf("legacy_monthly not imported: %v", err)
	}
	if u2.PasswordPlain != "pass222" || u2.FirstLoginAt == nil || u2.ExpiresAt == nil {
		t.Fatalf("expected password & computed expiration on legacy_monthly, got %+v", u2)
	}

	// Verify restored locked user
	u3, err := repo.GetUserByUsername(ctx, "legacy_locked")
	if err != nil || u3.Status != "locked" || u3.LockReason != "Unpaid invoice" {
		t.Fatalf("expected locked user with reason, got %+v", u3)
	}

	// Verify 6-Month-50GB-Monthly group attributes
	g6, err := repo.GetGroupByName(ctx, "6-Month-50GB-Monthly")
	if err != nil {
		t.Fatalf("group 6-Month-50GB-Monthly missing: %v", err)
	}
	if g6.DurationValue != 6 || g6.DurationUnit != "months" || g6.TrafficMode != "monthly" || g6.MonthlyTrafficBytes != 50*1024*1024*1024 {
		t.Fatalf("unexpected group attrs: %+v", g6)
	}
}

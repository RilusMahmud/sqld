package discover

import "testing"

func TestSlug(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"users.csv", "users"},
		{"User Data.csv", "user_data"},
		{"user-data.json", "user_data"},
		{"2024-orders.parquet", "_2024_orders"},
		{"___weird___.csv", "weird"},
		{".hidden.csv", "hidden"},
		{".csv", "table"},
		{"orders!!.csv", "orders"},
		{"a.b.c.csv", "a_b_c"},
		{"日本語.csv", "日本語"},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			got := Slug(tc.in)
			if got != tc.want {
				t.Errorf("Slug(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestResolveCollisions(t *testing.T) {
	files := []FileEntry{
		{Path: "/data/users.csv", Format: FormatCSV},
		{Path: "/data/users.json", Format: FormatJSON},
		{Path: "/data/orders.csv", Format: FormatCSV},
		{Path: "/data/sub/orders.csv", Format: FormatCSV},
	}
	got := ResolveCollisions(files)
	want := []string{"users_csv", "users_json", "orders", "orders_2"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

// TestResolveCollisionsMixedGroup exercises the case the dead-branch fix
// targeted: three files share a bare slug, one with a unique format and
// two with the same format. The unique format gets the suffix; the others
// fall through to numeric disambiguation.
func TestResolveCollisionsMixedGroup(t *testing.T) {
	files := []FileEntry{
		{Path: "/data/a.csv", Format: FormatCSV},
		{Path: "/data/sub/a.csv", Format: FormatCSV},
		{Path: "/data/a.json", Format: FormatJSON},
	}
	got := ResolveCollisions(files)
	want := []string{"a", "a_2", "a_json"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("[%d] = %q, want %q (full: %v)", i, got[i], want[i], got)
		}
	}
}

func TestResolveCollisionsNoConflicts(t *testing.T) {
	files := []FileEntry{
		{Path: "/data/users.csv", Format: FormatCSV},
		{Path: "/data/orders.json", Format: FormatJSON},
	}
	got := ResolveCollisions(files)
	if got[0] != "users" || got[1] != "orders" {
		t.Errorf("got %v, want [users orders]", got)
	}
}

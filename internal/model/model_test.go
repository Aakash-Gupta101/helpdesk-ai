package model

import "testing"

func TestIsStaff(t *testing.T) {
	for role, want := range map[Role]bool{RoleCustomer: false, RoleStaff: true, RoleAdmin: true, "": false} {
		if got := (Actor{Role: role}).IsStaff(); got != want {
			t.Errorf("IsStaff(%q) = %v, want %v", role, got, want)
		}
	}
}

func TestEnumListsMatchTheCourse(t *testing.T) {
	if got := Categories(); len(got) != 4 || got[0] != CategoryBilling || got[3] != CategoryOther {
		t.Errorf("categories = %v", got)
	}
	if got := Priorities(); len(got) != 4 || got[0] != PriorityLow || got[3] != PriorityUrgent {
		t.Errorf("priorities = %v", got)
	}
	// Each call returns a new slice, so changing one cannot change the rules.
	Categories()[0] = "hacked"
	if Categories()[0] != CategoryBilling {
		t.Error("category list can be changed from outside")
	}
	if (KBArticle{}).TableName() != "kb_articles" || (AIDraft{}).TableName() != "ai_drafts" {
		t.Error("table names wrong")
	}
}

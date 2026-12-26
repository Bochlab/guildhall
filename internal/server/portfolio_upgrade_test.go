package server_test

import (
	"os"
	"testing"
	"testing/fstest"
)

// Open a v0.1.0 database with a learner in two Classes. The new tables must accept
// a portfolio for the existing Assignment without recreating any roster entries.
func TestCampaignPortfoliosUpgradeFromV010(t *testing.T) {
	a := newEmptyApp(t)
	a.open()
	first, err := os.ReadFile("../db/schema/0001_start.sql")
	if err != nil {
		t.Fatal(err)
	}
	a.pool.UseSchema(fstest.MapFS{"0001_start.sql": {Data: first}})
	migrate := func() {
		t.Helper()
		if err := a.pool.Migrate(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	migrate()
	a.sql("INSERT INTO people(id,email,password_hash) VALUES (7,'reader@example.org','')")
	a.sql("INSERT INTO classes(id,name,key) VALUES (8,'A','a'),(9,'B','b')")
	a.sql("INSERT INTO class_people(id,class_id,person_id) VALUES (10,8,7),(11,9,7)")
	a.sql("INSERT INTO assignments(id,kind,slug,created_by,title,goal) VALUES (12,'campaign','','staff@example.org','Receipts','Interpret a receipt')")
	a.sql("INSERT INTO assignment_classes(assignment_id,class_id) VALUES (12,9)")
	a.pool.UseSchema(os.DirFS("../db/schema"))
	migrate()
	a.sql("INSERT INTO campaign_rubrics(assignment_id,rubric) VALUES (12,'{}')")
	a.sql("INSERT INTO campaign_portfolios(assignment_id,person_id,revision,submission,mark,previous_mark,shared_feedback) VALUES (12,7,1,'My evidence','null','null','')")
	migrate()
	if n := a.count(`SELECT count(*) FROM campaign_portfolios f JOIN people p ON p.id=f.person_id
 JOIN class_people cp ON cp.person_id=p.id JOIN classes c ON c.id=cp.class_id
 JOIN assignments a ON a.id=f.assignment_id JOIN assignment_classes ac ON ac.assignment_id=a.id
 WHERE f.submission='My evidence' AND p.email='reader@example.org' AND ac.class_id=9 AND a.title='Receipts'
 AND ((cp.id=10 AND c.name='A') OR (cp.id=11 AND c.name='B'))`); n != 2 {
		t.Fatalf("lost the portfolio or a Class membership: got %d rows", n)
	}
}

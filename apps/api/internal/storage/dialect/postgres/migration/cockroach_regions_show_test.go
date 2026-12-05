package migration

import "testing"

// The table as SHOW CREATE TABLE printed it on the nine-region preview cluster
// (2026-12-05), with type annotations.

func TestRegionTableReadsShowCreateTable(t *testing.T) {
	create := "CREATE TABLE zitadel_nextgen.tokens (\n\tproject_id STRING NOT NULL,\n\ttoken_id STRING NOT NULL,\n\tclient_id STRING NULL,\n\thome_region public.crdb_internal_region NOT NULL AS (CASE substr(project_id, length(project_id) - 15:::INT8, 1:::INT8) WHEN 'D':::STRING THEN 'aws-eu-west-1':::STRING WHEN 'K':::STRING THEN 'aws-eu-west-2':::STRING WHEN 'N':::STRING THEN 'aws-us-east-1':::STRING WHEN 'H':::STRING THEN 'aws-us-east-2':::STRING WHEN 'W':::STRING THEN 'aws-us-west-2':::STRING WHEN 'A':::STRING THEN 'aws-ap-southeast-1':::STRING WHEN 'M':::STRING THEN 'aws-ap-south-1':::STRING WHEN 'J':::STRING THEN 'aws-ap-southeast-3':::STRING ELSE 'aws-eu-central-1':::STRING END::public.crdb_internal_region) STORED,\n\tCONSTRAINT tokens_pkey PRIMARY KEY (project_id ASC, token_id ASC),\n\tCONSTRAINT tokens_token_id_check CHECK (token_id != '':::STRING)\n) LOCALITY REGIONAL BY ROW AS home_region;"
	tbl := parseRegionTable("tokens", create)
	if tbl.rowBy != "home_region" {
		t.Fatalf("rowBy %q", tbl.rowBy)
	}
	nine, err := parseCockroachRegions("E=aws-eu-central-1,K=aws-eu-west-2,D=aws-eu-west-1,N=aws-us-east-1,H=aws-us-east-2,W=aws-us-west-2,A=aws-ap-southeast-1,J=aws-ap-southeast-3,M=aws-ap-south-1")
	if err != nil {
		t.Fatal(err)
	}
	stmt, err := tbl.step(nine, "")
	if err != nil || stmt != "" {
		t.Fatalf("nine regions: stmt %q err %v", stmt, err)
	}
	six, _ := parseCockroachRegions("E=aws-eu-central-1,K=aws-eu-west-2,D=aws-eu-west-1,N=aws-us-east-1,H=aws-us-east-2,W=aws-us-west-2")
	stmt, err = tbl.step(six, "")
	t.Logf("six regions step: %q err %v", stmt, err)
	if err != nil || stmt == "" {
		t.Fatal("expected a step")
	}
}

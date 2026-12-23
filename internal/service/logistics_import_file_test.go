package service

import "testing"

func TestParseLogisticsImportCSV(t *testing.T) {
	csv := "\uFEFF流水号,订单号,物流单号,物流公司,物流公司编码\n46,122040-35594413_81117,TN001,https://auspost.com.au,AUSPOST\n"
	rows, err := parseLogisticsImportFile("a.csv", []byte(csv))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].OrderNo != "122040-35594413_81117" {
		t.Fatalf("unexpected rows: %+v", rows)
	}
}

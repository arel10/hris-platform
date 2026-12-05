package audit

import "testing"

func TestMaskPreservesSafeMetadataAndMasksSecrets(t *testing.T) {
	in := map[string]any{
		"account_number":       "1300099887766",
		"account_number_last4": "7766",
		"npwp":                 "091234567890000",
		"npwp_set":             true,
		"bpjs_kesehatan_no":    "0009876543210",
		"bpjs_set":             true,
		"recovery_codes_count": 8,
		"password":             "secret",
		"nested": map[string]any{
			"national_id": "3171012345678901",
			"full_name":   "Siti",
		},
	}
	out := Mask(in).(map[string]any)
	for _, masked := range []string{"account_number", "npwp", "bpjs_kesehatan_no", "password"} {
		if out[masked] != "***" {
			t.Errorf("field %s seharusnya disamarkan, dapat: %v", masked, out[masked])
		}
	}
	if out["account_number_last4"] != "7766" || out["npwp_set"] != true || out["bpjs_set"] != true || out["recovery_codes_count"] != 8 {
		t.Errorf("metadata aman ikut tersamarkan: %+v", out)
	}
	nested := out["nested"].(map[string]any)
	if nested["national_id"] != "***" || nested["full_name"] != "Siti" {
		t.Errorf("nested mask salah: %+v", nested)
	}
}

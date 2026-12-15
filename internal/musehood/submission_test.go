package musehood

import "testing"

func TestMessageSubmissionID(t *testing.T) {
	f := setup(t, nil)
	body := object{"text": "@Plamo satu", "submissionId": uuid()}
	first := f.api("POST", "/api/message", body, 202)
	retry := f.api("POST", "/api/message", body, 202)
	if first["jobId"] == nil || retry["jobId"] != first["jobId"] {
		t.Fatal("pengiriman ulang membuat pekerjaan baru")
	}
	body["submissionId"] = uuid()
	if f.api("POST", "/api/message", body, 202)["jobId"] == first["jobId"] {
		t.Fatal("dua kiriman berbeda dianggap sama")
	}
}

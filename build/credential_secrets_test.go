package build

import (
	"encoding/json"
	"testing"
)

// Secret references must reach the server alone: empty inline fields would make it reject the request.
func TestCredentialSecretsMarshalWithoutInlineFields(t *testing.T) {
	ascKey := "name/VMBY3VYW4U/APP_STORE_CONNECT_API_KEY"
	uploadKey := "name/com.example.app/ANDROID_UPLOAD_KEY"
	play := "name/GOOGLE_PLAY_OAUTH"
	certificate := "name/TEAM/DISTRIBUTION"
	for _, tc := range []struct {
		value any
		want  string
	}{
		{XcodeBuildExecRequestCloudSigning{Method: "app-store-connect", TeamID: "VMBY3VYW4U", APIKeySecret: &ascKey},
			`{"method":"app-store-connect","teamId":"VMBY3VYW4U","apiKeySecret":"name/VMBY3VYW4U/APP_STORE_CONNECT_API_KEY"}`},
		{AppStoreUploadConfig{APIKeySecret: &ascKey}, `{"apiKeySecret":"name/VMBY3VYW4U/APP_STORE_CONNECT_API_KEY"}`},
		{GradleSigningConfig{KeystoreSecret: &uploadKey}, `{"keystoreSecret":"name/com.example.app/ANDROID_UPLOAD_KEY"}`},
		{XcodeBuildExecRequestSigning{CertificateSecret: &certificate, ProvisioningProfileSecrets: []string{"name/TEAM/profile"}},
			`{"certificateSecret":"name/TEAM/DISTRIBUTION","provisioningProfileSecrets":["name/TEAM/profile"]}`},
		{GradlePlaystoreConfig{CredentialsSecret: &play}, `{"credentialsSecret":"name/GOOGLE_PLAY_OAUTH"}`},
	} {
		got, err := json.Marshal(tc.value)
		if err != nil || string(got) != tc.want {
			t.Errorf("marshal %T = %s, %v; want %s", tc.value, got, err, tc.want)
		}
	}
}

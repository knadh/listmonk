package models

import "gopkg.in/volatiletech/null.v6"

// OIDCRoleMapping maps an exact OIDC claim value to the roles assigned
// when an OIDC user is automatically created.
type OIDCRoleMapping struct {
	Claim      string `json:"claim" koanf:"claim"`
	Match      string `json:"match" koanf:"match"`
	UserRoleID *int   `json:"user_role_id,omitempty" koanf:"user_role_id"`
	ListRoleID *int   `json:"list_role_id,omitempty" koanf:"list_role_id"`
}

// IMAPSent is the optional Sent mailbox of one SMTP server.
type IMAPSent struct {
	Enabled  bool   `json:"enabled"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	TLSType  string `json:"tls_type"`
	Username string `json:"username"`
	Password string `json:"password,omitempty"`
	Folder   string `json:"folder"`
}

// Settings represents the app settings stored in the DB.
type Settings struct {
	AppSiteName                   string   `json:"app.site_name"`
	AppRootURL                    string   `json:"app.root_url"`
	AppLogoURL                    string   `json:"app.logo_url"`
	AppFaviconURL                 string   `json:"app.favicon_url"`
	AppFromEmail                  []string `json:"app.from_email"`
	AppNotifyEmails               []string `json:"app.notify_emails"`
	EnablePublicSubPage           bool     `json:"app.enable_public_subscription_page"`
	EnablePublicSubAPI            bool     `json:"app.enable_public_subscription_api"`
	EnablePublicArchive           bool     `json:"app.enable_public_archive"`
	EnablePublicArchiveRSSContent bool     `json:"app.enable_public_archive_rss_content"`
	ShowOptinPage                 bool     `json:"app.show_optin_page"`
	SendOptinConfirmation         bool     `json:"app.send_optin_confirmation"`
	CheckUpdates                  bool     `json:"app.check_updates"`
	AppLang                       string   `json:"app.lang"`

	AppBatchSize             int    `json:"app.batch_size"`
	AppConcurrency           int    `json:"app.concurrency"`
	AppMaxSendErrors         int    `json:"app.max_send_errors"`
	AppMessageRate           int    `json:"app.message_rate"`
	CacheSlowQueries         bool   `json:"app.cache_slow_queries"`
	CacheSlowQueriesInterval string `json:"app.cache_slow_queries_interval"`

	AppMessageSlidingWindow         bool   `json:"app.message_sliding_window"`
	AppMessageSlidingWindowDuration string `json:"app.message_sliding_window_duration"`
	AppMessageSlidingWindowRate     int    `json:"app.message_sliding_window_rate"`

	PrivacyIndividualTracking bool     `json:"privacy.individual_tracking"`
	PrivacyDisableTracking    bool     `json:"privacy.disable_tracking"`
	PrivacyUnsubHeader        bool     `json:"privacy.unsubscribe_header"`
	PrivacyAllowBlocklist     bool     `json:"privacy.allow_blocklist"`
	PrivacyAllowPreferences   bool     `json:"privacy.allow_preferences"`
	PrivacyAllowExport        bool     `json:"privacy.allow_export"`
	PrivacyAllowWipe          bool     `json:"privacy.allow_wipe"`
	PrivacyExportable         []string `json:"privacy.exportable"`
	PrivacyRecordOptinIP      bool     `json:"privacy.record_optin_ip"`
	DomainBlocklist           []string `json:"privacy.domain_blocklist"`
	DomainAllowlist           []string `json:"privacy.domain_allowlist"`

	SecurityCaptcha struct {
		Altcha struct {
			Enabled    bool `json:"enabled"`
			Complexity int  `json:"complexity"`
		} `json:"altcha"`
		HCaptcha struct {
			Enabled bool   `json:"enabled"`
			Key     string `json:"key"`
			Secret  string `json:"secret"`
		} `json:"hcaptcha"`
	} `json:"security.captcha"`

	OIDC struct {
		Enabled           bool              `json:"enabled"`
		Logout            bool              `json:"logout"`
		VerifyEmail       bool              `json:"verify_email"`
		ProviderURL       string            `json:"provider_url"`
		RedirectURL       string            `json:"redirect_url"`
		ProviderName      string            `json:"provider_name"`
		ClientID          string            `json:"client_id"`
		ClientSecret      string            `json:"client_secret"`
		AutoCreateUsers   bool              `json:"auto_create_users"`
		AutoSyncRoles     bool              `json:"auto_sync_roles"`
		DefaultUserRoleID null.Int          `json:"default_user_role_id"`
		DefaultListRoleID null.Int          `json:"default_list_role_id"`
		Roles             []OIDCRoleMapping `json:"roles"`
	} `json:"security.oidc"`

	SecuritySessionDuration string   `json:"security.session_duration"`
	SecurityTrustedURLs     []string `json:"security.trusted_urls"`
	SecuritySignedLinks     struct {
		Enabled bool   `json:"enabled"`
		TTL     string `json:"ttl"`
	} `json:"security.signed_links"`

	UploadProvider    string   `json:"upload.provider"`
	UploadMaxFileSize int64    `json:"upload.max_file_size"`
	UploadExtensions  []string `json:"upload.extensions"`
	UploadFilesystem  struct {
		UploadPath string `json:"upload_path"`
		UploadURI  string `json:"upload_uri"`
	} `json:"upload.filesystem"`
	UploadS3 struct {
		URL                string `json:"url"`
		PublicURL          string `json:"public_url"`
		AwsAccessKeyID     string `json:"aws_access_key_id"`
		AwsDefaultRegion   string `json:"aws_default_region"`
		AwsSecretAccessKey string `json:"aws_secret_access_key,omitempty"`
		Bucket             string `json:"bucket"`
		BucketDomain       string `json:"bucket_domain"`
		BucketPath         string `json:"bucket_path"`
		BucketType         string `json:"bucket_type"`
		Expiry             string `json:"expiry"`
	} `json:"upload.s3"`

	SMTP []struct {
		IMAPSent           IMAPSent            `json:"imap_sent,omitzero"`
		Name               string              `json:"name"`
		UUID               string              `json:"uuid"`
		Enabled            bool                `json:"enabled"`
		Host               string              `json:"host"`
		HelloHostname      string              `json:"hello_hostname"`
		Port               int                 `json:"port"`
		AuthProtocol       string              `json:"auth_protocol"`
		Username           string              `json:"username"`
		Password           string              `json:"password,omitempty"`
		EmailHeaders       []map[string]string `json:"email_headers"`
		MaxConns           int                 `json:"max_conns"`
		MaxMsgRetries      int                 `json:"max_msg_retries"`
		MsgRetryDelay      string              `json:"msg_retry_delay"`
		IdleTimeout        string              `json:"idle_timeout"`
		WaitTimeout        string              `json:"wait_timeout"`
		TLSType            string              `json:"tls_type"`
		TLSSkipVerify      bool                `json:"tls_skip_verify"`
		FromAddresses      []string            `json:"from_addresses"`
		ExcludeFromDefault bool                `json:"exclude_from_default"`
	} `json:"smtp"`

	Messengers []struct {
		UUID          string `json:"uuid"`
		Enabled       bool   `json:"enabled"`
		Name          string `json:"name"`
		RootURL       string `json:"root_url"`
		Username      string `json:"username"`
		Password      string `json:"password,omitempty"`
		MaxConns      int    `json:"max_conns"`
		Timeout       string `json:"timeout"`
		MaxMsgRetries int    `json:"max_msg_retries"`
	} `json:"messengers"`

	BounceEnabled        bool `json:"bounce.enabled"`
	BounceEnableWebhooks bool `json:"bounce.webhooks_enabled"`
	BounceActions        map[string]struct {
		Count  int    `json:"count"`
		Action string `json:"action"`
	} `json:"bounce.actions"`
	BounceSES struct {
		Enabled   bool     `json:"enabled"`
		TopicARNs []string `json:"topic_arns"`
	} `json:"bounce.ses"`
	BounceSendgrid struct {
		Enabled bool   `json:"enabled"`
		Key     string `json:"key"`
	} `json:"bounce.sendgrid"`
	BounceAzure struct {
		Enabled            bool   `json:"enabled"`
		SharedSecret       string `json:"shared_secret"`
		SharedSecretHeader string `json:"shared_secret_header"`
	} `json:"bounce.azure"`
	BouncePostmark struct {
		Enabled  bool   `json:"enabled"`
		Username string `json:"username"`
		Password string `json:"password"`
	} `json:"bounce.postmark"`
	BounceForwardEmail struct {
		Enabled bool   `json:"enabled"`
		Key     string `json:"key"`
	} `json:"bounce.forwardemail"`
	BounceLettermint struct {
		Enabled bool   `json:"enabled"`
		Key     string `json:"key"`
	} `json:"bounce.lettermint"`
	BounceBoxes []struct {
		UUID          string `json:"uuid"`
		Enabled       bool   `json:"enabled"`
		Type          string `json:"type"`
		Host          string `json:"host"`
		Port          int    `json:"port"`
		AuthProtocol  string `json:"auth_protocol"`
		ReturnPath    string `json:"return_path"`
		Username      string `json:"username"`
		Password      string `json:"password,omitempty"`
		TLSEnabled    bool   `json:"tls_enabled"`
		TLSSkipVerify bool   `json:"tls_skip_verify"`
		ScanInterval  string `json:"scan_interval"`
	} `json:"bounce.mailboxes"`

	MaintenanceDB struct {
		Vacuum         bool   `json:"vacuum"`
		VacuumInterval string `json:"vacuum_cron_interval"`
	} `json:"maintenance.db"`

	AdminCustomCSS  string `json:"appearance.admin.custom_css"`
	AdminCustomJS   string `json:"appearance.admin.custom_js"`
	PublicCustomCSS string `json:"appearance.public.custom_css"`
	PublicCustomJS  string `json:"appearance.public.custom_js"`
}

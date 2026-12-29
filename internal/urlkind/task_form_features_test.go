package urlkind

import "testing"

func TestDetectTaskFormFeatures(t *testing.T) {
	cases := []struct {
		name string
		urls []string
		want TaskFormFeatures
	}{
		{"空输入", nil, TaskFormFeatures{}},
		{"空白行", []string{"  ", ""}, TaskFormFeatures{}},
		{"未识别前缀", []string{"ht"}, TaskFormFeatures{}},
		{"不支持的scheme", []string{"ed2k://|file|x|1|hash|/"}, TaskFormFeatures{}},
		{
			"HTTP",
			[]string{"http://example.com/a.zip"},
			TaskFormFeatures{Credentials: true, HTTPHeaders: true},
		},
		{
			"HTTPS",
			[]string{"https://example.com/a.zip"},
			TaskFormFeatures{Credentials: true, HTTPHeaders: true, InsecureTLS: true},
		},
		{
			"WebDAV",
			[]string{"webdav://nas.local/share/a.bin"},
			TaskFormFeatures{Credentials: true, InlineCredentials: true, HTTPHeaders: true, InsecureTLS: true},
		},
		{
			"FTP只要账号密码",
			[]string{"ftp://example.com/pub/a.zip"},
			TaskFormFeatures{Credentials: true, InlineCredentials: true},
		},
		{
			"磁力链接",
			[]string{"magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567"},
			TaskFormFeatures{BT: true},
		},
		{
			"本地种子文件",
			[]string{"/tmp/demo.torrent"},
			TaskFormFeatures{BT: true},
		},
		{
			"同协议HTTPS批量",
			[]string{"https://example.com/a.zip", "https://example.com/b.zip"},
			TaskFormFeatures{Credentials: true, HTTPHeaders: true, InsecureTLS: true},
		},
		{
			"HTTP与HTTPS混合不显示纯TLS项",
			[]string{"http://example.com/a.zip", "https://example.com/b.zip"},
			TaskFormFeatures{Credentials: true, HTTPHeaders: true},
		},
		{
			"HTTP与FTP混合只显示凭据",
			[]string{"http://example.com/a.zip", "ftp://example.com/b.zip"},
			TaskFormFeatures{Credentials: true},
		},
		{
			"批量含无法识别项则不显示协议项",
			[]string{"https://example.com/a.zip", "foo"},
			TaskFormFeatures{},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := DetectTaskFormFeatures(tc.urls); got != tc.want {
				t.Errorf("DetectTaskFormFeatures(%v) = %+v, want %+v", tc.urls, got, tc.want)
			}
		})
	}
}

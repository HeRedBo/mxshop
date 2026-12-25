package provider

import (
	"crypto"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

const (
	aliyunName          = "aliyun"
	defaultExpireSec    = 3000
	pubKeyURLHeader     = "x-oss-pub-key-url"
	authorizationHeader = "authorization"
	pubKeyFetchTimeout  = 5 * time.Second
	pubKeyMaxBodySize   = 64 * 1024
)

type policyConfig struct {
	Expiration string     `json:"expiration"`
	Conditions [][]string `json:"conditions"`
}

type callbackParam struct {
	CallbackURL      string `json:"callbackUrl"`
	CallbackBody     string `json:"callbackBody"`
	CallbackBodyType string `json:"callbackBodyType"`
}

type aliyunSigner struct{}

// NewAliyun 返回阿里云 OSS 的签名与回调验签实现。
func NewAliyun() Signer {
	return &aliyunSigner{}
}

func init() {
	Register(NewAliyun())
}

func (s *aliyunSigner) Name() string {
	return aliyunName
}

// PolicyToken 生成 OSS PostObject 直传所需的 policy 与签名。
func (s *aliyunSigner) PolicyToken(cred Credentials) (map[string]any, error) {
	if cred.AccessKeyID == "" || cred.AccessKeySecret == "" {
		return nil, errors.New("aliyun: access_key_id or access_key_secret is empty")
	}

	expireSeconds := cred.ExpireSeconds
	if expireSeconds <= 0 {
		expireSeconds = defaultExpireSec
	}
	expire := time.Now().Unix() + expireSeconds

	policy := policyConfig{
		Expiration: time.Unix(expire, 0).UTC().Format("2006-01-02T15:04:05Z"),
		Conditions: [][]string{{"starts-with", "$key", cred.UploadDir}},
	}
	policyJSON, err := json.Marshal(policy)
	if err != nil {
		return nil, fmt.Errorf("aliyun: marshal policy: %w", err)
	}
	policyBase64 := base64.StdEncoding.EncodeToString(policyJSON)

	mac := hmac.New(sha1.New, []byte(cred.AccessKeySecret))
	mac.Write([]byte(policyBase64))
	signature := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	callbackBase64 := ""
	if cred.CallbackURL != "" {
		callback := callbackParam{
			CallbackURL:      cred.CallbackURL,
			CallbackBody:     "filename=${object}&size=${size}&mimeType=${mimeType}&height=${imageInfo.height}&width=${imageInfo.width}",
			CallbackBodyType: "application/x-www-form-urlencoded",
		}
		callbackJSON, err := json.Marshal(callback)
		if err != nil {
			return nil, fmt.Errorf("aliyun: marshal callback: %w", err)
		}
		callbackBase64 = base64.StdEncoding.EncodeToString(callbackJSON)
	}

	return map[string]any{
		"accessid":  cred.AccessKeyID,
		"host":      cred.Host,
		"expire":    expire,
		"signature": signature,
		"policy":    policyBase64,
		"dir":       cred.UploadDir,
		"callback":  callbackBase64,
		"provider":  aliyunName,
	}, nil
}

// VerifyCallback 校验 OSS 回调请求的 RSA 签名。
func (s *aliyunSigner) VerifyCallback(req *CallbackRequest) error {
	if req == nil {
		return errors.New("aliyun: nil callback request")
	}

	pubKeyURLBase64 := req.Headers.Get(pubKeyURLHeader)
	if pubKeyURLBase64 == "" {
		return fmt.Errorf("aliyun: missing header %s", pubKeyURLHeader)
	}
	pubKeyURLBytes, err := base64.StdEncoding.DecodeString(pubKeyURLBase64)
	if err != nil {
		return fmt.Errorf("aliyun: decode %s: %w", pubKeyURLHeader, err)
	}
	pubKeyPEM, err := fetchPublicKey(string(pubKeyURLBytes), req.HTTPGet)
	if err != nil {
		return fmt.Errorf("aliyun: fetch public key: %w", err)
	}

	authBase64 := req.Headers.Get(authorizationHeader)
	if authBase64 == "" {
		return fmt.Errorf("aliyun: missing header %s", authorizationHeader)
	}
	authorization, err := base64.StdEncoding.DecodeString(authBase64)
	if err != nil {
		return fmt.Errorf("aliyun: decode %s: %w", authorizationHeader, err)
	}

	path, err := url.PathUnescape(req.URLPath)
	if err != nil {
		return fmt.Errorf("aliyun: unescape url path: %w", err)
	}
	var md5Source string
	if req.RawQuery == "" {
		md5Source = path + "\n" + string(req.Body)
	} else {
		md5Source = path + "?" + req.RawQuery + "\n" + string(req.Body)
	}
	sum := md5.Sum([]byte(md5Source))

	block, _ := pem.Decode(pubKeyPEM)
	if block == nil {
		return errors.New("aliyun: invalid public key pem")
	}
	pubKeyAny, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return fmt.Errorf("aliyun: parse public key: %w", err)
	}
	pubKey, ok := pubKeyAny.(*rsa.PublicKey)
	if !ok {
		return errors.New("aliyun: public key is not RSA")
	}
	if err := rsa.VerifyPKCS1v15(pubKey, crypto.MD5, sum[:], authorization); err != nil {
		return fmt.Errorf("aliyun: verify signature: %w", err)
	}
	return nil
}

// fetchPublicKey 获取 OSS 公钥内容；httpGet 非空时优先使用注入的实现。
func fetchPublicKey(pubKeyURL string, httpGet func(string) ([]byte, error)) ([]byte, error) {
	if pubKeyURL == "" {
		return nil, errors.New("aliyun: empty public key url")
	}
	if httpGet != nil {
		return httpGet(pubKeyURL)
	}
	client := &http.Client{Timeout: pubKeyFetchTimeout}
	resp, err := client.Get(pubKeyURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("aliyun: public key status %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, pubKeyMaxBodySize))
}

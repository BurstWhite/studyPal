package zju

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"regexp"
)

const (
	loginURL     = "https://zjuam.zju.edu.cn/cas/login"
	publicKeyURL = "https://zjuam.zju.edu.cn/cas/v2/getPubKey"
	ssoCookie    = "iPlanetDirectoryPro"
)

// LoginError means the account was rejected: wrong password, locked, or a
// captcha is needed.
type LoginError struct{ Message string }

func (e *LoginError) Error() string { return e.Message }

// encryptPassword encrypts the way the login page does: unpadded RSA over the
// UTF-8 bytes read as one big-endian integer, as zero-padded hex. The scheme
// is the site's, not a choice made here.
func encryptPassword(password, modulusHex, exponentHex string) (string, error) {
	if password == "" {
		return "", &LoginError{"密码不能为空"}
	}
	modulus, okM := new(big.Int).SetString(modulusHex, 16)
	exponent, okE := new(big.Int).SetString(exponentHex, 16)
	if !okM || !okE || modulus.Sign() <= 0 {
		return "", errors.New("统一身份认证没有返回公钥")
	}
	message := new(big.Int).SetBytes([]byte(password))
	if message.Cmp(modulus) >= 0 {
		return "", &LoginError{"密码过长"}
	}
	return fmt.Sprintf("%0*x", len(modulusHex), message.Exp(message, exponent, modulus)), nil
}

var (
	errorMessage   = regexp.MustCompile(`(?is)id="errormsg"[^>]*>(.*?)</p>`)
	executionToken = regexp.MustCompile(`name="execution"\s+value="([^"]+)"`)
)

// loginPageError is the message the login page shows after a rejected attempt.
func loginPageError(body string) string {
	if match := errorMessage.FindStringSubmatch(body); match != nil {
		return stripTags(match[1])
	}
	return ""
}

// Login signs in to the unified authentication service and leaves the single
// sign-on cookie in the session. It returns a *LoginError when the account is
// rejected.
func (s *Session) Login(username, password string) error {
	// The execution token and the cookies set here belong to one form session.
	form, err := s.request(loginURL, nil, nil)
	if err != nil {
		return err
	}
	execution := executionToken.FindSubmatch(form.body)
	if execution == nil {
		return fmt.Errorf("统一身份认证登录页格式有变（HTTP %d）", form.status)
	}
	keyPage, err := s.request(publicKeyURL, nil, nil)
	if err != nil {
		return err
	}
	var key struct{ Modulus, Exponent string }
	if json.Unmarshal(keyPage.body, &key) != nil || key.Modulus == "" || key.Exponent == "" {
		return errors.New("统一身份认证没有返回公钥")
	}
	encrypted, err := encryptPassword(password, key.Modulus, key.Exponent)
	if err != nil {
		return err
	}
	result, err := s.request(loginURL, url.Values{
		"username":   {username},
		"password":   {encrypted},
		"execution":  {string(execution[1])},
		"_eventId":   {"submit"},
		"rememberMe": {"true"},
	}, nil)
	if err != nil {
		return err
	}
	if s.signedIn() {
		return nil
	}
	if message := loginPageError(string(result.body)); message != "" {
		return &LoginError{message}
	}
	return &LoginError{fmt.Sprintf("登录失败（HTTP %d），可能需要先在浏览器里完成一次验证", result.status)}
}

func (s *Session) signedIn() bool { return s.jar.has(ssoCookie, loginURL) }

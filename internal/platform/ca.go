// ca.go —— 本地 CA 根证书生成/加载/导出（crypto/x509，跨平台无 cgo）。
// CA 落盘于绿色目录 ca/ 下：ca.crt（PEM）+ ca.key（PKCS8 私钥）；生成一次复用。
package platform

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"time"
)

const (
	caDirName     = "ca"
	caCertFile    = "ca.crt"
	caKeyFile     = "ca.key"
	caCommonName  = "NetPocket Root CA"
	caBits        = 2048
	caValidYears  = 10
	maxSerialBits = 128
)

// CaKeyPair CA 证书对（内存形态，proxyengine MITM 用）。
type CaKeyPair struct {
	Certificate *x509.Certificate
	PrivateKey  *rsa.PrivateKey
	CertPEM     []byte
	Fingerprint string
	GeneratedAt string
	CertPath    string
}

// CaDirPath 返回绿色目录下 ca/ 绝对路径（rootDir 为 sessions 根，CA 在其同级）。
func CaDirPath(rootDir string) string {
	return filepath.Join(filepath.Dir(rootDir), caDirName)
}

// EnsureCa 加载既有 CA；不存在则生成并落盘（幂等，正式版首次启动调用）。
func EnsureCa(rootDir string) (*CaKeyPair, error) {
	dir := CaDirPath(rootDir)
	certPath := filepath.Join(dir, caCertFile)
	keyPath := filepath.Join(dir, caKeyFile)

	// 已有 → 复用
	if pair, err := loadCaPair(certPath, keyPath); err == nil {
		return pair, nil
	} else if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, errCaPartial) {
		// 文件存在但损坏 → 报错，避免静默覆盖用户已有证书
		return nil, fmt.Errorf("platform: CA 证书文件损坏，请先重新生成: %w", err)
	}

	// 生成新 CA
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("platform: 创建 ca 目录失败: %w", err)
	}
	key, err := rsa.GenerateKey(rand.Reader, caBits)
	if err != nil {
		return nil, fmt.Errorf("platform: 生成 CA 私钥失败: %w", err)
	}
	now := time.Now()
	tpl := &x509.Certificate{
		SerialNumber: randomSerial(),
		Subject: pkix.Name{
			CommonName:   caCommonName,
			Organization: []string{"NetPocket Portable"},
			Country:      []string{"CN"},
		},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.AddDate(caValidYears, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            1,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return nil, fmt.Errorf("platform: 自签 CA 证书失败: %w", err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	if err := os.WriteFile(certPath, certPEM, 0o644); err != nil {
		return nil, fmt.Errorf("platform: 写 ca.crt 失败: %w", err)
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		return nil, fmt.Errorf("platform: 写 ca.key 失败: %w", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	return &CaKeyPair{
		Certificate: cert,
		PrivateKey:  key,
		CertPEM:     certPEM,
		Fingerprint: FullFingerprint(der),
		GeneratedAt: now.Format("2006-01-02 15:04:05"),
		CertPath:    certPath,
	}, nil
}

// regenerateCa 显式重签 CA（覆盖旧证书；用户点击「重新生成」才调用）。
// 导出适配层 RegenerateCa(rootDir) (CaInfo, error) 在各 OS 的 checks 实现文件中提供。
func regenerateCa(rootDir string) (*CaKeyPair, error) {
	dir := CaDirPath(rootDir)
	// 先删除旧文件，EnsureCa 走生成路径
	if err := os.Remove(filepath.Join(dir, caCertFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err := os.Remove(filepath.Join(dir, caKeyFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return EnsureCa(rootDir)
}

// ExportCaCert 把 CA 证书导出为 .crt 文件（NetPocket-Root-CA.crt），返回导出路径。
func ExportCaCert(rootDir, destDir string) (string, error) {
	pair, err := EnsureCa(rootDir)
	if err != nil {
		return "", err
	}
	dest := destDir
	if dest == "" {
		dest = filepath.Dir(CaDirPath(rootDir))
	}
	out := filepath.Join(dest, "NetPocket-Root-CA.crt")
	if err := os.WriteFile(out, pair.CertPEM, 0o644); err != nil {
		return "", fmt.Errorf("platform: 导出 CA 证书失败: %w", err)
	}
	return out, nil
}

// FullFingerprint 完整 SHA-256 指纹（hex 冒号分隔），证书库比对用。
func FullFingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	parts := make([]string, 0, len(sum))
	for _, b := range sum {
		parts = append(parts, hex.EncodeToString([]byte{b}))
	}
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += ":"
		}
		out += p
	}
	return out
}

// errCaPartial 证书/私钥只有一个存在时的内部哨兵错误。
var errCaPartial = errors.New("platform: CA 证书/私钥不完整")

func loadCaPair(certPath, keyPath string) (*CaKeyPair, error) {
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return nil, err // 含 ErrNotExist
	}
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, errCaPartial
		}
		return nil, err
	}
	block, _ := pem.Decode(certPEM)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, fmt.Errorf("platform: ca.crt 不是有效的 PEM 证书")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, err
	}
	kb, _ := pem.Decode(keyPEM)
	if kb == nil {
		return nil, fmt.Errorf("platform: ca.key 不是有效的 PEM 私钥")
	}
	var key *rsa.PrivateKey
	if kb.Type == "RSA PRIVATE KEY" {
		key, err = x509.ParsePKCS1PrivateKey(kb.Bytes)
	} else {
		var k any
		k, err = x509.ParsePKCS8PrivateKey(kb.Bytes)
		if err == nil {
			var ok bool
			key, ok = k.(*rsa.PrivateKey)
			if !ok {
				err = fmt.Errorf("platform: ca.key 非 RSA 私钥")
			}
		}
	}
	if err != nil {
		return nil, err
	}
	return &CaKeyPair{
		Certificate: cert,
		PrivateKey:  key,
		CertPEM:     certPEM,
		Fingerprint: FullFingerprint(block.Bytes),
		GeneratedAt: cert.NotBefore.Format("2006-01-02 15:04:05"),
		CertPath:    certPath,
	}, nil
}

func randomSerial() *big.Int {
	limit := new(big.Int).Lsh(big.NewInt(1), maxSerialBits)
	serial, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return big.NewInt(time.Now().UnixNano()) // 降级：时间熵
	}
	return serial
}

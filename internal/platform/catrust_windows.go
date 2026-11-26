//go:build windows

// catrust_windows.go —— Windows 证书信任库枚举（crypt32，经 x/sys/windows 原生绑定），
// 按完整 SHA-256 指纹比对 NetPocket CA。用途：环境自检 env-ca 项 + LoadCaInfo/RegenerateCa 的 Trusted 字段。
package platform

import (
	"crypto/sha256"
	"encoding/hex"
	"unsafe"

	"golang.org/x/sys/windows"
)

// certTrustedInRootStores 在 CurrentUser\Root 与 LocalMachine\Root 两个受信任根证书库中
// 按完整 SHA-256 指纹查找 NetPocket CA；任一命中即视为已信任。
func certTrustedInRootStores(fullFp string) bool {
	want := normalizeFp(fullFp)
	if want == "" {
		return false
	}
	// 先查当前用户库（NetPocket 引导用户安装到 CurrentUser\Root），再查本机库兜底。
	return certStoreContains(false, want) || certStoreContains(true, want)
}

// certStoreContains 打开指定系统 Root 库逐张枚举证书比对指纹（小写连续 hex）。
func certStoreContains(lm bool, wantHex string) bool {
	name, err := windows.UTF16PtrFromString("Root")
	if err != nil {
		return false
	}
	flags := uint32(windows.CERT_STORE_OPEN_EXISTING_FLAG)
	if lm {
		flags |= windows.CERT_SYSTEM_STORE_LOCAL_MACHINE
	} else {
		flags |= windows.CERT_SYSTEM_STORE_CURRENT_USER
	}
	store, err := windows.CertOpenStore(
		windows.CERT_STORE_PROV_SYSTEM_W, 0, 0,
		flags, uintptr(unsafe.Pointer(name)),
	)
	if err != nil {
		return false
	}
	defer windows.CertCloseStore(store, 0)

	var prev *windows.CertContext
	for {
		ctx, err := windows.CertEnumCertificatesInStore(store, prev)
		if err != nil || ctx == nil {
			return false
		}
		if ctx.EncodedCert != nil && ctx.Length > 0 {
			der := unsafe.Slice(ctx.EncodedCert, ctx.Length)
			sum := sha256.Sum256(der)
			if hex.EncodeToString(sum[:]) == wantHex {
				// 命中返回时该 ctx 不会再被下一次枚举调用释放，须显式释放避免泄漏。
				_ = windows.CertFreeCertificateContext(ctx)
				return true
			}
		}
		prev = ctx
	}
}

// normalizeFp 完整指纹（冒号分隔 hex）→ 连续小写 hex（64 字符），供证书库逐张比对。
func normalizeFp(fp string) string {
	out := make([]byte, 0, len(fp))
	for i := 0; i < len(fp); i++ {
		c := fp[i]
		if c == ':' {
			continue
		}
		if c >= 'A' && c <= 'F' {
			c += 32
		}
		out = append(out, c)
	}
	return string(out)
}

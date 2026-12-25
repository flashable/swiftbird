package api

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
)

const releaseStorageDir = "./data/releases"

var safeFilenameRe = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

var allowedReleaseExts = map[string]bool{
	".exe": true,
	".msi": true,
	".dmg": true,
	".pkg": true,
	".apk": true,
	".ipa": true,
	".hap": true,
	".app": true,
	".zip": true,
	".gz":  true,
}

func (s *Server) handleAdminUpdateRelease(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid release id"})
		return
	}
	var rel model.AppRelease
	if err := s.db.First(&rel, uint(id)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "release not found"})
		return
	}
	var req struct {
		Platform      *string `json:"platform"`
		Version       *string `json:"version"`
		VersionCode   *int    `json:"version_code"`
		Arch          *string `json:"arch"`
		MinOSVersion  *string `json:"min_os_version"`
		FileName      *string `json:"file_name"`
		FileSizeBytes *int64  `json:"file_size_bytes"`
		ForceUpdate   *bool   `json:"force_update"`
		DownloadURL   *string `json:"download_url"`
		SHA256        *string `json:"sha256"`
		Changelog     *string `json:"changelog"`
		Published     *bool   `json:"published"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Platform != nil && strings.TrimSpace(*req.Platform) != "" {
		rel.Platform = strings.ToLower(strings.TrimSpace(*req.Platform))
	}
	if req.Version != nil && strings.TrimSpace(*req.Version) != "" {
		rel.Version = strings.TrimSpace(*req.Version)
	}
	if req.VersionCode != nil && *req.VersionCode > 0 {
		rel.VersionCode = *req.VersionCode
	}
	if req.Arch != nil {
		rel.Arch = strings.TrimSpace(*req.Arch)
	}
	if req.MinOSVersion != nil {
		rel.MinOSVersion = strings.TrimSpace(*req.MinOSVersion)
	}
	if req.FileName != nil {
		rel.FileName = strings.TrimSpace(*req.FileName)
	}
	if req.FileSizeBytes != nil && *req.FileSizeBytes >= 0 {
		rel.FileSizeBytes = *req.FileSizeBytes
	}
	if req.ForceUpdate != nil {
		rel.ForceUpdate = *req.ForceUpdate
	}
	if req.DownloadURL != nil && strings.TrimSpace(*req.DownloadURL) != "" {
		rel.DownloadURL = strings.TrimSpace(*req.DownloadURL)
	}
	if req.SHA256 != nil {
		rel.SHA256 = strings.TrimSpace(*req.SHA256)
	}
	if req.Changelog != nil {
		rel.Changelog = strings.TrimSpace(*req.Changelog)
	}
	if req.Published != nil {
		rel.Published = *req.Published
	}
	if err := s.db.Save(&rel).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	// Guarantee only ONE live release per platform is shown on the official website
	if rel.Published {
		_ = s.db.Model(&model.AppRelease{}).
			Where("platform = ? AND id <> ? AND published = ?", rel.Platform, rel.ID, true).
			Update("published", false).Error
	}
	c.JSON(http.StatusOK, gin.H{"release": rel})
}

func (s *Server) handleAdminDeleteRelease(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid release id"})
		return
	}
	_ = s.db.Delete(&model.AppRelease{}, uint(id)).Error
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

// handleAdminUploadReleasePackage accepts an installer binary, stores it in ./data/releases,
// computes SHA256 + byte size, and returns a ready-to-use /downloads/<filename> URL.
func (s *Server) handleAdminUploadReleasePackage(c *gin.Context) {
	fileHeader, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请上传安装包文件 (field: file)"})
		return
	}
	if fileHeader.Size > 250*1024*1024 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "单个安装包大小不能超过 250 MB"})
		return
	}

	rawName := filepath.Base(fileHeader.Filename)
	ext := strings.ToLower(filepath.Ext(rawName))
	if !allowedReleaseExts[ext] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "仅支持 .exe/.msi/.dmg/.pkg/.apk/.ipa/.hap/.zip/.gz 安装包格式"})
		return
	}
	safeName := safeFilenameRe.ReplaceAllString(rawName, "_")
	if safeName == "" || safeName == "." || safeName == ".." {
		c.JSON(http.StatusBadRequest, gin.H{"error": "文件名不合法"})
		return
	}

	if err := os.MkdirAll(releaseStorageDir, 0o755); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create release dir"})
		return
	}

	src, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer src.Close()

	dstPath := filepath.Join(releaseStorageDir, safeName)
	dst, err := os.Create(dstPath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer dst.Close()

	h := sha256.New()
	written, err := io.Copy(io.MultiWriter(dst, h), src)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	sum := hex.EncodeToString(h.Sum(nil))

	scheme := "http"
	if c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	host := c.Request.Host
	if host == "" {
		host = "127.0.0.1:8088"
	}
	downloadURL := fmt.Sprintf("%s://%s/downloads/%s", scheme, host, safeName)

	c.JSON(http.StatusOK, gin.H{
		"file_name":       safeName,
		"file_size_bytes": written,
		"sha256":          sum,
		"download_url":    downloadURL,
	})
}

func (s *Server) handlePublicDownloadRelease(c *gin.Context) {
	name := filepath.Base(strings.TrimSpace(c.Param("filename")))
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid filename"})
		return
	}
	fullPath := filepath.Join(releaseStorageDir, name)
	info, err := os.Stat(fullPath)
	if err != nil || info.IsDir() {
		c.JSON(http.StatusNotFound, gin.H{"error": "安装包文件不存在，请先在管理后台上传"})
		return
	}

	// Best-effort download counter increment on actual GET downloads (not HEAD probes)
	if c.Request.Method == http.MethodGet {
		_ = s.db.Model(&model.AppRelease{}).
			Where("file_name = ? OR download_url LIKE ?", name, "%/downloads/"+name).
			UpdateColumn("download_count", gorm.Expr("download_count + 1")).Error
	}

	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	c.File(fullPath)
}

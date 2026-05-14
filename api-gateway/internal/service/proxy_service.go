package service

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/repository"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type ProxyService struct {
	proxyRepo *repository.ProxyRepository
}

func NewProxyService(proxyRepo *repository.ProxyRepository) *ProxyService {
	return &ProxyService{proxyRepo: proxyRepo}
}

func (s *ProxyService) ListProxies(ctx context.Context, userID primitive.ObjectID) ([]*model.Proxy, error) {
	return s.proxyRepo.FindByUserID(ctx, userID)
}

func (s *ProxyService) CreateProxy(ctx context.Context, userID primitive.ObjectID, proxy *model.Proxy) error {
	proxy.UserID = userID
	proxy.Status = "active"
	proxy.IsUsed = false
	return s.proxyRepo.Create(ctx, proxy)
}

func (s *ProxyService) ImportProxies(ctx context.Context, userID primitive.ObjectID, proxies []*model.Proxy) error {
	for _, p := range proxies {
		p.UserID = userID
		p.Status = "active"
		p.IsUsed = false
	}
	return s.proxyRepo.CreateBatch(ctx, proxies)
}

func (s *ProxyService) GetProxy(ctx context.Context, id primitive.ObjectID) (*model.Proxy, error) {
	return s.proxyRepo.FindByID(ctx, id)
}

func (s *ProxyService) UpdateProxy(ctx context.Context, id primitive.ObjectID, proxy *model.Proxy) error {
	existing, err := s.proxyRepo.FindByID(ctx, id)
	if err != nil || existing == nil {
		return fmt.Errorf("proxy not found")
	}
	proxy.ID = id
	proxy.UserID = existing.UserID
	proxy.IsUsed = existing.IsUsed
	proxy.DeviceID = existing.DeviceID
	proxy.DeviceName = existing.DeviceName
	return s.proxyRepo.Update(ctx, proxy)
}

func (s *ProxyService) DeleteProxy(ctx context.Context, id primitive.ObjectID) error {
	proxy, err := s.proxyRepo.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if proxy != nil && proxy.IsUsed {
		return fmt.Errorf("proxy is in use, cannot delete")
	}
	return s.proxyRepo.Delete(ctx, id)
}

func (s *ProxyService) TestProxy(ctx context.Context, id primitive.ObjectID) (*model.ProxyTestResult, error) {
	proxy, err := s.proxyRepo.FindByID(ctx, id)
	if err != nil || proxy == nil {
		return nil, fmt.Errorf("proxy not found")
	}

	result := &model.ProxyTestResult{
		ProxyID: id,
	}

	start := time.Now()
	client := &http.Client{
		Transport: &http.Transport{
			Proxy: func(req *http.Request) (*url.URL, error) {
				proxyURL := proxy.URL
				// socks5h -> socks5: Go net/http supports socks5 but not socks5h scheme
				if len(proxyURL) >= 8 && proxyURL[:8] == "socks5h:" {
					proxyURL = "socks5:" + proxyURL[8:]
				}
				return url.Parse(proxyURL)
			},
		},
		Timeout: 10 * time.Second,
	}

	resp, err := client.Get("http://ip-api.com/json/")
	result.Latency = int(time.Since(start).Milliseconds())

	if err != nil {
		result.Success = false
		result.Error = err.Error()
		proxy.Status = "inactive"
	} else {
		defer resp.Body.Close()
		result.Success = resp.StatusCode == 200
		if !result.Success {
			result.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
			proxy.Status = "inactive"
		} else {
			proxy.Status = "active"
			proxy.Latency = result.Latency
		}
	}

	_ = s.proxyRepo.Update(ctx, proxy)
	return result, nil
}

func (s *ProxyService) BatchTestProxies(ctx context.Context, ids []primitive.ObjectID) ([]*model.ProxyTestResult, error) {
	results := make([]*model.ProxyTestResult, len(ids))
	for i, id := range ids {
		result, err := s.TestProxy(ctx, id)
		if err != nil {
			results[i] = &model.ProxyTestResult{
				ProxyID: id,
				Success: false,
				Error:   err.Error(),
			}
		} else {
			results[i] = result
		}
	}
	return results, nil
}

func (s *ProxyService) UpdateUsageStatus(ctx context.Context, id primitive.ObjectID, isUsed bool, deviceID *primitive.ObjectID, deviceName string) error {
	return s.proxyRepo.UpdateUsageStatus(ctx, id, isUsed, deviceID, deviceName)
}

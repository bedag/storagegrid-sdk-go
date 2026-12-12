package services

import (
	"context"
	"fmt"
	"net/url"

	"github.com/bedag/storagegrid-sdk-go/models"
)

const (
	tenantEndpoint        string = "/grid/accounts"
	accountsCacheEndpoint string = "/grid/accounts-cache"
	// tenantPageSize is how many tenants List asks for per request; the grid returns 25 without a limit.
	tenantPageSize = 100
)

// TenantServiceInterface defines the contract for tenant service operations
type TenantServiceInterface interface {
	List(ctx context.Context) (*[]models.Tenant, error)
	GetById(ctx context.Context, id string) (*models.Tenant, error)
	Create(ctx context.Context, tenant *models.Tenant) (*models.Tenant, error)
	Update(ctx context.Context, tenant *models.Tenant) (*models.Tenant, error)
	Delete(ctx context.Context, id string) error
	GetUsage(ctx context.Context, id string) (*models.TenantUsage, error)
	ListUsage(ctx context.Context) (*[]models.TenantUsageEntry, error)
	GetUsageWithBuckets(ctx context.Context, id string) (*models.TenantUsage, error)
}

type TenantService struct {
	client HTTPClient
}

func NewTenantService(client HTTPClient) *TenantService {
	return &TenantService{client: client}
}

// List returns every tenant on the grid. The grid pages /grid/accounts, so List follows the
// marker (the last ID of the previous page) until a page comes back empty.
func (s *TenantService) List(ctx context.Context) (*[]models.Tenant, error) {
	tenants := []models.Tenant{}
	marker := ""
	for {
		path := fmt.Sprintf("%s?limit=%d", tenantEndpoint, tenantPageSize)
		if marker != "" {
			path += "&marker=" + url.QueryEscape(marker)
		}

		page := []models.Tenant{}
		response := models.Response{Data: &page}
		if err := s.client.DoParsed(ctx, "GET", path, nil, &response); err != nil {
			return nil, err
		}
		if len(page) == 0 {
			return &tenants, nil
		}

		last := page[len(page)-1].Id
		if last == marker {
			return nil, fmt.Errorf("listing tenants: the grid returned the same page again after marker %s", marker)
		}
		tenants = append(tenants, page...)
		marker = last
	}
}

func (s *TenantService) GetById(ctx context.Context, id string) (*models.Tenant, error) {
	response := models.Response{}
	response.Data = &models.Tenant{}
	err := s.client.DoParsed(ctx, "GET", tenantEndpoint+"/"+id, nil, &response)
	if err != nil {
		return nil, err
	}

	tenant := response.Data.(*models.Tenant)

	return tenant, nil
}

func (s *TenantService) Create(ctx context.Context, tenant *models.Tenant) (*models.Tenant, error) {
	response := models.Response{}
	response.Data = &models.Tenant{}
	err := s.client.DoParsed(ctx, "POST", tenantEndpoint, tenant, &response)
	if err != nil {
		return nil, err
	}

	tenant = response.Data.(*models.Tenant)

	return tenant, nil
}

func (s *TenantService) Update(ctx context.Context, tenant *models.Tenant) (*models.Tenant, error) {
	response := models.Response{}
	response.Data = &models.Tenant{}
	err := s.client.DoParsed(ctx, "PUT", tenantEndpoint+"/"+tenant.Id, tenant, &response)
	if err != nil {
		return nil, err
	}

	tenant = response.Data.(*models.Tenant)

	return tenant, nil
}

func (s *TenantService) Delete(ctx context.Context, id string) error {
	err := s.client.DoParsed(ctx, "DELETE", tenantEndpoint+"/"+id, nil, nil)
	if err != nil {
		return err
	}

	return nil
}

func (s *TenantService) GetUsage(ctx context.Context, id string) (*models.TenantUsage, error) {
	response := models.Response{}
	response.Data = &models.TenantUsage{}

	err := s.client.DoParsed(ctx, "GET", tenantEndpoint+"/"+id+"/usage", nil, &response)
	if err != nil {
		return nil, err
	}

	usage := response.Data.(*models.TenantUsage)
	return usage, nil
}

// ListUsage returns cached per-tenant usage for all tenants in one call.
func (s *TenantService) ListUsage(ctx context.Context) (*[]models.TenantUsageEntry, error) {
	response := models.Response{}
	response.Data = &[]models.TenantUsageEntry{}

	err := s.client.DoParsed(ctx, "GET", accountsCacheEndpoint, nil, &response)
	if err != nil {
		return nil, err
	}

	return response.Data.(*[]models.TenantUsageEntry), nil
}

// GetUsageWithBuckets returns tenant usage including per-bucket statistics.
func (s *TenantService) GetUsageWithBuckets(ctx context.Context, id string) (*models.TenantUsage, error) {
	response := models.Response{}
	response.Data = &models.TenantUsage{}

	err := s.client.DoParsed(ctx, "GET", tenantEndpoint+"/"+id+"/usage?includeBucketDetail=true", nil, &response)
	if err != nil {
		return nil, err
	}

	return response.Data.(*models.TenantUsage), nil
}

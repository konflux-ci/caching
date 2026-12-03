package testhelpers

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	certmanagerv1 "github.com/cert-manager/cert-manager/pkg/apis/certmanager/v1"
	certmanagermeta "github.com/cert-manager/cert-manager/pkg/apis/meta/v1"
	certmanagerclient "github.com/cert-manager/cert-manager/pkg/client/clientset/versioned"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// NginxValues holds Helm values for nginx configuration
type NginxValues struct {
	// Enabled must NOT have omitempty since we need to explicitly set false to disable
	Enabled      bool                   `json:"enabled"`
	Name         string                 `json:"name,omitempty"`
	Namespace    string                 `json:"namespace,omitempty"`
	ReplicaCount int                    `json:"replicaCount,omitempty"`
	TLS          *NginxTLSValues        `json:"tls,omitempty"`
	Upstream     *NginxUpstreamValues   `json:"upstream,omitempty"`
	Auth         *NginxAuthValues       `json:"auth,omitempty"`
	SubFilters   []NginxSubFilterValues `json:"subFilters,omitempty"`
	Cache        *NginxCacheValues      `json:"cache,omitempty"`
	Service      *NginxServiceValues    `json:"service,omitempty"`
	Affinity     json.RawMessage        `json:"affinity,omitempty"`
	Exporter     *NginxExporterValues   `json:"exporter,omitempty"`
}

// NginxSubFilterValues configures an ngx_http_sub_module rewrite location.
type NginxSubFilterValues struct {
	Location           string               `json:"location"`
	Filters            []NginxSubFilterPair `json:"filters"`
	Once               *bool                `json:"once,omitempty"`
	Types              []string             `json:"types,omitempty"`
	DisableCompression *bool                `json:"disableCompression,omitempty"`
}

// NginxSubFilterPair is one sub_filter string/replacement pair.
type NginxSubFilterPair struct {
	String      string `json:"string"`
	Replacement string `json:"replacement"`
}

// NginxExporterValues holds access-log-exporter sidecar configuration
// Note: The exporter is always deployed with nginx (no enabled flag)
type NginxExporterValues struct {
	// Resources can be customized if needed
	Resources json.RawMessage `json:"resources,omitempty"`
}

// NginxTLSValues holds TLS configuration
type NginxTLSValues struct {
	Enabled    bool   `json:"enabled"`
	SecretName string `json:"secretName,omitempty"`
}

// NginxUpstreamValues holds upstream server configuration
type NginxUpstreamValues struct {
	URL         string `json:"url,omitempty"`
	ReadTimeout string `json:"readTimeout,omitempty"`
}

// NginxAuthValues holds authorization header injection configuration
type NginxAuthValues struct {
	Enabled    bool   `json:"enabled"`
	SecretName string `json:"secretName,omitempty"`
}

// NginxCacheValues holds cache configuration
type NginxCacheValues struct {
	AllowList []string `json:"allowList,omitempty"`
	// RedirectAllowHosts is a pointer so unset (nil) keeps chart defaults while
	// &[]string{} writes an explicit empty list (allow all redirects — no host filtering).
	RedirectAllowHosts *[]string `json:"redirectAllowHosts,omitempty"`
	Size               int       `json:"size,omitempty"`
	TTL                string    `json:"ttl,omitempty"`
}

// NginxServiceValues holds service configuration
type NginxServiceValues struct {
	Type                string            `json:"type,omitempty"`
	Port                int               `json:"port,omitempty"`
	TrafficDistribution string            `json:"trafficDistribution,omitempty"`
	Annotations         map[string]string `json:"annotations,omitempty"`
}

// NewNginxClient creates an HTTP client for requests to nginx
func NewNginxClient() *http.Client {
	transport := &http.Transport{
		DisableKeepAlives: true,
	}

	return &http.Client{
		Transport: transport,
		Timeout:   Timeout,
	}
}

// GetNginxURL returns the URL for the nginx service
func GetNginxURL() string {
	return fmt.Sprintf("http://%s.%s.svc.cluster.local:%d", NginxServiceName, NginxNamespace, NginxPort)
}

// NewNginxHTTPSClient creates HTTPS client with custom CA
func NewNginxHTTPSClient(caCert []byte) (*http.Client, error) {
	caCertPool := x509.NewCertPool()
	if !caCertPool.AppendCertsFromPEM(caCert) {
		return nil, fmt.Errorf("failed to append CA cert to pool")
	}
	tlsConfig := &tls.Config{
		RootCAs: caCertPool,
	}
	transport := &http.Transport{
		TLSClientConfig:   tlsConfig,
		DisableKeepAlives: true,
	}
	return &http.Client{
		Transport: transport,
		Timeout:   Timeout,
	}, nil
}

// GetNginxHTTPSURL returns HTTPS URL for nginx service
func GetNginxHTTPSURL() string {
	return fmt.Sprintf("https://%s.%s.svc.cluster.local:%d", NginxServiceName, NginxNamespace, NginxHTTPSPort)
}

// CreateNginxCertificate creates a cert-manager Certificate resource for nginx
func CreateNginxCertificate(ctx context.Context, client *certmanagerclient.Clientset, secretName string) error {
	cert := &certmanagerv1.Certificate{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "nginx-cert",
			Namespace: NginxNamespace,
		},
		Spec: certmanagerv1.CertificateSpec{
			SecretName:  secretName,
			Duration:    &metav1.Duration{Duration: time.Hour * 24},
			RenewBefore: &metav1.Duration{Duration: time.Hour * 12},
			Subject: &certmanagerv1.X509Subject{
				Organizations: []string{"konflux"},
			},
			DNSNames: []string{
				NginxServiceName,
				fmt.Sprintf("%s.%s.svc", NginxServiceName, NginxNamespace),
				fmt.Sprintf("%s.%s.svc.cluster.local", NginxServiceName, NginxNamespace),
			},
			PrivateKey: &certmanagerv1.CertificatePrivateKey{
				Algorithm: certmanagerv1.ECDSAKeyAlgorithm,
				Size:      256,
			},
			IssuerRef: certmanagermeta.IssuerReference{
				Name:  "test-server-ca-issuer",
				Kind:  "ClusterIssuer",
				Group: "cert-manager.io",
			},
		},
	}

	_, err := client.CertmanagerV1().Certificates(NginxNamespace).Create(ctx, cert, metav1.CreateOptions{})
	return err
}

// DeleteNginxCertificate deletes the cert-manager Certificate resource for nginx
func DeleteNginxCertificate(ctx context.Context, client *certmanagerclient.Clientset) error {
	return client.CertmanagerV1().Certificates(NginxNamespace).Delete(ctx, "nginx-cert", metav1.DeleteOptions{})
}

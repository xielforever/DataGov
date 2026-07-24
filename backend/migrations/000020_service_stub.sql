-- migration 000020: service module stub tables
CREATE TABLE IF NOT EXISTS data_service_apis (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL,
    api_url TEXT NOT NULL,
    request_method VARCHAR(10) NOT NULL DEFAULT 'GET',
    status VARCHAR(50) NOT NULL DEFAULT 'draft',
    description TEXT,
    created_by VARCHAR(255),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS data_service_shares (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    api_id UUID NOT NULL REFERENCES data_service_apis(id),
    target_app_id VARCHAR(255) NOT NULL,
    auth_method VARCHAR(50) NOT NULL DEFAULT 'token',
    rate_limit_per_min INTEGER NOT NULL DEFAULT 60,
    status VARCHAR(50) NOT NULL DEFAULT 'active',
    created_by VARCHAR(255),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ
);

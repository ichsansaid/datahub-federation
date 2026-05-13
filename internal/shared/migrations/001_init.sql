-- 001_init.sql
-- Initial database schema for Datahub Federation
-- Creates all core tables for Service Discovery, Schema Registry,
-- Relations, Tenant Management, Audit Logging, and View Impact Tracking.

-- ============================================================
-- Service Discovery
-- ============================================================

CREATE TABLE services (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) UNIQUE NOT NULL,
    base_url VARCHAR(1024),
    root_path VARCHAR(512) DEFAULT '',
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE service_paths (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    service_id UUID REFERENCES services(id) ON DELETE CASCADE,
    path VARCHAR(512) NOT NULL,
    UNIQUE(service_id, path)
);

CREATE TABLE service_entities (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    service_id UUID REFERENCES services(id) ON DELETE CASCADE,
    entity_name VARCHAR(255) NOT NULL,
    UNIQUE(service_id, entity_name)
);

-- Index for entity lookups across services
CREATE INDEX idx_service_entities_entity_name ON service_entities(entity_name);

-- ============================================================
-- Schema Registry
-- ============================================================

CREATE TABLE schema_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    service_id UUID REFERENCES services(id) ON DELETE CASCADE,
    version INT NOT NULL,
    schema_metadata JSONB NOT NULL,
    changes JSONB,
    compatibility_mode VARCHAR(20) DEFAULT 'BACKWARD',
    created_at TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE(service_id, version)
);

-- Index for version lookups by service
CREATE INDEX idx_schema_versions_service_version ON schema_versions(service_id, version);

-- ============================================================
-- Relations
-- ============================================================

CREATE TABLE intra_service_relations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    service_id UUID REFERENCES services(id) ON DELETE CASCADE,
    source_entity VARCHAR(255) NOT NULL,
    source_field VARCHAR(255) NOT NULL,
    target_entity VARCHAR(255) NOT NULL,
    target_field VARCHAR(255) NOT NULL,
    schema_version_id UUID REFERENCES schema_versions(id),
    UNIQUE(service_id, source_entity, source_field, target_entity, target_field)
);

CREATE TABLE cross_service_relations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source_service_id UUID REFERENCES services(id) ON DELETE CASCADE,
    source_entity VARCHAR(255) NOT NULL,
    source_field VARCHAR(255) NOT NULL,
    target_service_id UUID REFERENCES services(id) ON DELETE CASCADE,
    target_entity VARCHAR(255) NOT NULL,
    target_field VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- Tenant Management
-- ============================================================

CREATE TABLE tenants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) UNIQUE NOT NULL,
    api_key VARCHAR(512),
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE tenant_views (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    response_format VARCHAR(20) NOT NULL CHECK (response_format IN ('flatten', 'template')),
    response_template JSONB,
    restricted_fields JSONB DEFAULT '[]',
    is_valid BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE(tenant_id, name)
);

-- ============================================================
-- Audit Log
-- ============================================================

CREATE TABLE audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID REFERENCES tenants(id),
    view_name VARCHAR(255),
    entities TEXT[],
    status INT,
    duration_ms BIGINT,
    request_path VARCHAR(1024),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

-- Indexes for audit_logs
CREATE INDEX idx_audit_logs_tenant ON audit_logs(tenant_id);
CREATE INDEX idx_audit_logs_created ON audit_logs(created_at DESC);
CREATE INDEX idx_audit_logs_tenant_created ON audit_logs(tenant_id, created_at DESC);

-- ============================================================
-- View Impact Tracking
-- ============================================================

CREATE TABLE view_entity_references (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    view_id UUID REFERENCES tenant_views(id) ON DELETE CASCADE,
    entity_name VARCHAR(255) NOT NULL,
    field_name VARCHAR(255),
    UNIQUE(view_id, entity_name, field_name)
);

-- 002_rbac.sql
-- RBAC tables for user authentication and authorization

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username VARCHAR(100) UNIQUE NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    display_name VARCHAR(255) NOT NULL,
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE roles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(50) UNIQUE NOT NULL,
    description VARCHAR(255),
    permissions JSONB NOT NULL DEFAULT '[]',
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE user_roles (
    user_id UUID REFERENCES users(id) ON DELETE CASCADE,
    role_id UUID REFERENCES roles(id) ON DELETE CASCADE,
    assigned_at TIMESTAMPTZ DEFAULT NOW(),
    PRIMARY KEY (user_id, role_id)
);

-- Indexes
CREATE INDEX idx_users_username ON users(username);
CREATE INDEX idx_user_roles_user ON user_roles(user_id);
CREATE INDEX idx_user_roles_role ON user_roles(role_id);

-- Seed predefined roles
INSERT INTO roles (id, name, description, permissions) VALUES
    (gen_random_uuid(), 'admin', 'Full system access', '["manage_tenants","manage_views","manage_services","manage_relations","view_audit","manage_schemas","manage_users"]'),
    (gen_random_uuid(), 'operator', 'Manage tenants, views, and relations', '["manage_tenants","manage_views","manage_relations","view_audit"]'),
    (gen_random_uuid(), 'viewer', 'Read-only access', '["view_audit"]');

-- Seed default admin user (password: "admin123" hashed with bcrypt cost 12)
INSERT INTO users (id, username, password_hash, display_name, is_active) VALUES
    (gen_random_uuid(), 'admin', '$2a$12$uTfB4MGMcEprzVFGVgoKa.hzy1fNfv.xQ2AQIKCxmk5zPSISf5SzC', 'System Administrator', TRUE);

-- Assign admin role to default admin user
INSERT INTO user_roles (user_id, role_id)
SELECT u.id, r.id
FROM users u, roles r
WHERE u.username = 'admin' AND r.name = 'admin';

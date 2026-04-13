function parseBoolean(value, defaultValue = true) {
    if (value === undefined || value === null || value === "") {
        return defaultValue;
    }

    return String(value).toLowerCase() === "true";
}

function parseExtraServices(rawValue) {
    if (!rawValue) {
        return [];
    }

    try {
        const parsed = JSON.parse(rawValue);
        if (!Array.isArray(parsed)) {
            return [];
        }

        return parsed
            .filter((service) => service && service.name && service.prefix && service.upstream)
            .map((service) => ({
                name: service.name,
                prefix: service.prefix,
                upstream: service.upstream,
                rewritePrefix: service.rewritePrefix || "",
                enabled: service.enabled !== false,
            }));
    } catch {
        return [];
    }
}

function getServiceRegistry() {
    const baseServices = [
        {
            name: "users",
            prefix: process.env.USERS_SERVICE_PREFIX || "/users",
            upstream: process.env.USERS_SERVICE_URL || "http://127.0.0.1:8080",
            rewritePrefix: process.env.USERS_SERVICE_REWRITE_PREFIX || "/api/v1",
            enabled: parseBoolean(process.env.USERS_SERVICE_ENABLED, true),
        },
        {
            name: "groups",
            prefix: process.env.GROUPS_SERVICE_PREFIX || "/groups",
            upstream: process.env.GROUPS_SERVICE_URL || "http://127.0.0.1:8081",
            rewritePrefix: process.env.GROUPS_SERVICE_REWRITE_PREFIX || "/api/v1/groups",
            enabled: parseBoolean(process.env.GROUPS_SERVICE_ENABLED, true),
        },
        {
            name: "tickets",
            prefix: process.env.TICKETS_SERVICE_PREFIX || "/tickets",
            upstream: process.env.TICKETS_SERVICE_URL || "http://127.0.0.1:8082",
            rewritePrefix: process.env.TICKETS_SERVICE_REWRITE_PREFIX || "/api/v1/tickets",
            enabled: parseBoolean(process.env.TICKETS_SERVICE_ENABLED, true),
        },
    ];

    const extraServices = parseExtraServices(process.env.EXTRA_SERVICES_JSON);
    return [...baseServices, ...extraServices].filter((service) => service.enabled);
}

module.exports = {
    getServiceRegistry,
};

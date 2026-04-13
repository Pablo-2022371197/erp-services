require("dotenv").config();

function parseInteger(value, fallback) {
    const parsed = Number.parseInt(value ?? "", 10);
    return Number.isFinite(parsed) ? parsed : fallback;
}

function loadConfig() {
    return {
        app: {
            port: parseInteger(process.env.APP_PORT || process.env.PORT, 8082),
            host: process.env.APP_HOST || "127.0.0.1",
        },
        db: {
            databaseUrl: (process.env.DATABASE_URL || "").trim(),
            host: process.env.DB_HOST || "",
            port: parseInteger(process.env.DB_PORT, 5432),
            user: process.env.DB_USER || "",
            password: process.env.DB_PASSWORD || "",
            database: process.env.DB_NAME || "",
            sslMode: (process.env.DB_SSLMODE || "disable").toLowerCase(),
        },
        jwt: {
            secret: process.env.JWT_SECRET || "defaultsecret",
            issuer: process.env.JWT_ISSUER || "tickets-service",
        },
    };
}

module.exports = {
    loadConfig,
};

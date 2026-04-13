const { Pool } = require("pg");

const REQUIRED_FUNCTIONS = [
    "fn_create_ticket(text,text,text,text,text,text,timestamptz)",
    "fn_get_ticket_by_id(uuid)",
    "fn_get_all_tickets()",
    "fn_get_tickets_by_estado(text)",
    "fn_update_ticket_status(uuid,text,text)",
    "fn_add_ticket_comment(uuid,text,text,timestamptz)",
    "fn_add_ticket_history(uuid,text,text,text,text,timestamptz)",
    "fn_delete_tickets_by_group_id(uuid)",
];

function resolveSSL(dbConfig) {
    if (dbConfig.databaseUrl && /sslmode=require/i.test(dbConfig.databaseUrl)) {
        return { rejectUnauthorized: false };
    }

    if (dbConfig.sslMode === "disable") {
        return false;
    }

    return { rejectUnauthorized: false };
}

function createPool(dbConfig) {
    if (dbConfig.databaseUrl) {
        return new Pool({
            connectionString: dbConfig.databaseUrl,
            ssl: resolveSSL(dbConfig),
            max: 10,
            idleTimeoutMillis: 30000,
        });
    }

    return new Pool({
        host: dbConfig.host,
        port: dbConfig.port,
        user: dbConfig.user,
        password: dbConfig.password,
        database: dbConfig.database,
        ssl: resolveSSL(dbConfig),
        max: 10,
        idleTimeoutMillis: 30000,
    });
}

async function ensureSchema(pool) {
    for (const signature of REQUIRED_FUNCTIONS) {
        const result = await pool.query("SELECT to_regprocedure($1) IS NOT NULL AS exists", [signature]);
        if (!result.rows[0]?.exists) {
            throw new Error(`funcion requerida no encontrada: ${signature}`);
        }
    }
}

module.exports = {
    createPool,
    ensureSchema,
};

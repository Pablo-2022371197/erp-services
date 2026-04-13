const jwt = require("jsonwebtoken");

const TOKEN_TYPE_ACCESS = "access";

function validateAccessToken(secret, tokenStr) {
    const decoded = jwt.verify(tokenStr, secret, {
        algorithms: ["HS256"],
    });

    if (!decoded || typeof decoded !== "object") {
        throw new Error("token invalido");
    }

    if (decoded.tokenType !== TOKEN_TYPE_ACCESS) {
        throw new Error("tipo de token invalido");
    }

    return decoded;
}

module.exports = {
    validateAccessToken,
};

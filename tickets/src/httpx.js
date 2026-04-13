const UUID_REGEX =
    /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;

function sendResponse(reply, statusCode, intOpCode, data) {
    return reply.code(statusCode).send({
        statusCode,
        intOpCode,
        data,
    });
}

function sendError(reply, statusCode, intOpCode, message) {
    return sendResponse(reply, statusCode, intOpCode, [{ message }]);
}

function isUUID(value) {
    return UUID_REGEX.test(String(value || ""));
}

module.exports = {
    sendResponse,
    sendError,
    isUUID,
};

#ifndef SLACKFMT_PASTEBOARD_H
#define SLACKFMT_PASTEBOARD_H

void slackfmt_write_pasteboard(const char *plain, int plainLen, const void *web, int webLen);

// Returns a malloc'd copy of the pasteboard's org.chromium.web-custom-data
// payload and writes its length to outLen, or NULL when the type is absent.
// The caller owns the buffer.
void *slackfmt_read_pasteboard(int *outLen);

#endif

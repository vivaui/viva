//go:build !ios

#ifndef VIVA_ATTENTION_DARWIN_H
#define VIVA_ATTENTION_DARWIN_H

/* Bounces the application's Dock tile once, the system's own way of drawing
 * attention when the application is not active. Main thread only. */
void viva_application_request_attention(void);

#endif

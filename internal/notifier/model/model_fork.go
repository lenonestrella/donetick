package model

// NotificationPlatformEmail is the fork's email channel (FORK.md: Email
// notifications). It is 100 rather than the next iota value so that a provider
// upstream adds later can never collide with rows already stored with it.
const NotificationPlatformEmail NotificationPlatform = 100

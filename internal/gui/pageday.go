package gui

// The usage:day read (plugin.PageReads): a day of usage for a plugin's
// page, by agent and by model, with the logos the Usage page draws for
// them. A page loads nothing but its own files and data: pictures
// (pagePolicy), so each logo comes as a data: URL, once for each name.

// maxPageIcon is the largest logo a read carries: a picture of the user's
// own past it is drawn as the generic one.
const maxPageIcon = 256 << 10

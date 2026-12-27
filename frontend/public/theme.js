// Sets the chosen theme before the first paint. A module would run too late, and the
// content security policy forbids scripts inside the page. See src/ui/theme.ts.
try {
  const theme = localStorage.getItem('theme');
  if (theme === 'light' || theme === 'dark') document.documentElement.dataset.theme = theme;
} catch {
  // The browser forbids the storage: the theme of the system stays.
}

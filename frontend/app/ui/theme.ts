const SCHEME_KEY = "theme";
const DEVICE_DARK = "(prefers-color-scheme: dark)";

export const THEME_SCRIPT = `(function(){var k="${SCHEME_KEY}",q=matchMedia("${DEVICE_DARK}"),c=document.documentElement.classList;function a(){var p=null;try{if(location.pathname.indexOf("/auth/")!==0)p=localStorage.getItem(k)}catch(e){}var d=p==="dark"||p!=="light"&&q.matches;c.toggle("dark",d);c.toggle("wa-dark",d);c.toggle("wa-light",!d)}a();q.addEventListener("change",a);addEventListener("storage",function(e){if(e.key===k||e.key===null)a()})})()`;

export function toggleScheme(): void {
  const classes = document.documentElement.classList;
  const dark = !classes.contains("wa-dark");
  classes.toggle("dark", dark);
  classes.toggle("wa-dark", dark);
  classes.toggle("wa-light", !dark);
  try {
    if (dark === matchMedia(DEVICE_DARK).matches) localStorage.removeItem(SCHEME_KEY);
    else localStorage.setItem(SCHEME_KEY, dark ? "dark" : "light");
  } catch {
    return;
  }
}

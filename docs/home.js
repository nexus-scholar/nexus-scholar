const language = document.querySelector('.language');
const preference = 'mouadh-home-language';

// Explicit language URLs stay shareable. Only the directory URL uses the preference.
try {
  if (document.documentElement.lang === 'en' && localStorage.getItem(preference) === 'ar') {
    location.replace('ar/' + location.search + location.hash);
  }
} catch {
  // Both pages still work when browser storage is disabled.
}

language.addEventListener('click', () => {
  language.hash = location.hash;
  try {
    localStorage.setItem(preference, language.hreflang);
  } catch {
    // Follow the ordinary link.
  }
});

const motion = matchMedia('(prefers-reduced-motion: no-preference)');
if (motion.matches && 'IntersectionObserver' in window) {
  const observer = new IntersectionObserver(entries => {
    for (const {target, isIntersecting} of entries) {
      if (!isIntersecting) continue;
      observer.unobserve(target);
      if (motion.matches && !target.matches(':focus-within, :target')) {
        target.classList.add('arrive');
      }
    }
  }, {rootMargin: '0px 0px -24px'});
  document.querySelectorAll('article').forEach(card => observer.observe(card));
}

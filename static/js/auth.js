const AUTH_API_BASE = 'https://auth-service-xyzpl3soya-nw.a.run.app/api/v1/auth';
const AUTH_TOKEN_KEY = 'rg_token';

function createAuthMixin() {
    return {
        authModalOpen: false,
        authMode: 'login',
        authLoading: false,
        authError: '',
        token: localStorage.getItem(AUTH_TOKEN_KEY) || '',
        user: null,
        authForm: { full_name: '', email: '', password: '', postcode: '' },

        openAuthModal(mode = 'login') {
            this.authMode = mode;
            this.authError = '';
            this.authModalOpen = true;
        },

        async fetchCurrentUser() {
            if (!this.token) return;
            try {
                const res = await fetch(`${AUTH_API_BASE}/me`, {
                    headers: { 'Authorization': `Bearer ${this.token}` }
                });
                if (res.ok) {
                    this.user = await res.json();
                } else {
                    this.logout();
                }
            } catch (e) {
                console.error('Failed to restore session:', e);
            }
        },

        async submitAuth() {
            this.authLoading = true;
            this.authError = '';
            const endpoint = this.authMode === 'login' ? '/login' : '/register';
            const payload = this.authMode === 'login'
                ? { email: this.authForm.email, password: this.authForm.password }
                : {
                    full_name: this.authForm.full_name,
                    email: this.authForm.email,
                    password: this.authForm.password,
                    postcode: this.authForm.postcode.trim().toUpperCase()
                };

            try {
                const res = await fetch(`${AUTH_API_BASE}${endpoint}`, {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify(payload)
                });
                const data = await res.json();
                if (!res.ok) {
                    this.authError = data.error || 'Authentication failed.';
                    return;
                }
                this.token = data.token;
                this.user = data.user;
                localStorage.setItem(AUTH_TOKEN_KEY, data.token);
                this.authModalOpen = false;
                this.authForm = { full_name: '', email: '', password: '', postcode: '' };
            } catch (e) {
                this.authError = 'Network error reaching auth service.';
            } finally {
                this.authLoading = false;
            }
        },

        logout() {
            this.token = '';
            this.user = null;
            localStorage.removeItem(AUTH_TOKEN_KEY);
        }
    };
}

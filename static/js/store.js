function storeApp() {
    return {
        ...createAuthMixin(),

        activeTab: 'combos',
        cartOpen: false,
        modalOpen: false,
        selectedBundle: null,
        cart: [],
        customQuantities: {},
        bundles: [],
        inventoryItems: [],
        orders: [],
        ordersLoading: false,
        ordersError: '',
        amazonProducts: [
            {
                asin: 'B0FHH83BLW',
                name: 'Lepro Rechargeable LED Torch (500lm)',
                description: 'High-lumen USB rechargeable waterproof tactical flashlight for blackouts.',
                price: 14.99,
                image_url: 'https://images.unsplash.com/photo-1513828583688-c52646db42da?auto=format&fit=crop&q=80&w=400',
                selected: false
            },
            {
                asin: 'B006QF3TW4',
                name: 'LifeStraw Personal Water Filter',
                description: 'Removes 99.9999% of waterborne bacteria & parasites—filters up to 4,000L.',
                price: 24.99,
                image_url: 'https://images.unsplash.com/photo-1548839140-29a749e1cf4d?auto=format&fit=crop&q=80&w=400',
                selected: false
            },
            {
                asin: 'B015P17M6E',
                name: 'Emergency Thermal Foil Blankets (Pack of 4)',
                description: 'Retains up to 90% of body heat; windproof and waterproof Mylar sheets.',
                price: 7.99,
                image_url: 'https://images.unsplash.com/photo-1584308666744-24d5c474f2ae?auto=format&fit=crop&q=80&w=400',
                selected: false
            }
        ],

        get amazonSelectedCount() {
            return this.amazonProducts.filter(p => p.selected).length;
        },

        async init() {
            if (this.token) {
                await this.fetchCurrentUser();
                await this.fetchOrders();
            }

            try {
                const res = await fetch('/api/v1/bundles');
                if (res.ok) {
                    const data = await res.json();
                    if (Array.isArray(data) && data.length > 0) {
                        this.bundles = data;
                    }
                }
            } catch (e) {
                console.error('Failed to load bundles:', e);
            }

            if (this.bundles.length === 0) {
                this.bundles = [
                    {
                        id: 'b1',
                        title: '7 Must Have Essentials',
                        category: 'Emergency Preparedness Kits',
                        tagline: 'Immediate 72-hour evacuation & survival basics.',
                        image_url: 'https://images.unsplash.com/photo-1518837695005-2083093ee35b?auto=format&fit=crop&q=80&w=600',
                        bundle_price: 49.99,
                        items: [
                            {id:'i1', name:'Trauma First Aid Kit', description:'Compact CE-certified field medical pouch', individual_price:15.00},
                            {id:'i2', name:'Collapsible Water Container', description:'10L BPA-free heavy-duty jerry can', individual_price:12.50}
                        ]
                    },
                    {
                        id: 'b2',
                        title: '12 The Necessary Home Kit',
                        category: 'Home Safety Kits',
                        tagline: 'Robust shelter-in-place resilience for utility and power outages.',
                        image_url: 'https://images.unsplash.com/photo-1510797215324-95aa89f43c33?auto=format&fit=crop&q=80&w=600',
                        bundle_price: 99.99,
                        items: [
                            {id:'i3', name:'Solar Power Bank 20000mAh', description:'Waterproof dual-USB rugged charger', individual_price:39.99},
                            {id:'i4', name:'Emergency Food Rations', description:'3600kcal long-life high energy bars', individual_price:8.50}
                        ]
                    },
                    {
                        id: 'b3',
                        title: '19 I Am Ready Family Pack',
                        category: 'Family Essentials',
                        tagline: 'Comprehensive multi-week defense and household survival configuration.',
                        image_url: 'https://images.unsplash.com/photo-1605910959675-2e28d06cc321?auto=format&fit=crop&q=80&w=600',
                        bundle_price: 179.99,
                        items: [
                            {id:'i5', name:'LED Rechargeable Headlamp', description:'Multi-mode hands-free head torch', individual_price:14.99},
                            {id:'i6', name:'Thermal Mylar Blankets', description:'Pack of 4 heavy-duty weather blankets', individual_price:9.99}
                        ]
                    }
                ];
            }

            try {
                const itemRes = await fetch('/api/v1/items');
                if (itemRes.ok) {
                    const itemData = await itemRes.json();
                    if (Array.isArray(itemData) && itemData.length > 0) {
                        this.inventoryItems = itemData;
                    }
                }
            } catch (e) {
                console.error('Failed to load BYOK items:', e);
            }

            if (this.inventoryItems.length === 0) {
                this.inventoryItems = [
                    { id: 'i1', name: 'First Aid Kit', category: 'First Aid', description: 'Compact trauma & bandage kit', individual_price: 15.00 },
                    { id: 'i2', name: 'Water Container (10L)', category: 'Water & Hydration', description: 'Collapsible BPA-free jerry can', individual_price: 12.50 }
                ];
            }

            if (typeof this.fetchAmazonProducts === 'function') {
                await this.fetchAmazonProducts();
            }
        },

        async fetchOrders() {
            this.ordersError = '';
            if (!this.token) {
                this.orders = [];
                return;
            }

            this.ordersLoading = true;
            try {
                const res = await fetch('/api/v1/orders', {
                    headers: {
                        Authorization: `Bearer ${this.token}`
                    }
                });
                if (res.status === 401) {
                    this.orders = [];
                    return;
                }
                if (!res.ok) {
                    throw new Error('Failed to load orders');
                }
                const data = await res.json();
                this.orders = Array.isArray(data) ? data : (Array.isArray(data.orders) ? data.orders : []);
            } catch (e) {
                console.error('Failed to load orders:', e);
                this.ordersError = 'Could not load order history right now.';
            } finally {
                this.ordersLoading = false;
            }
        },

        formatOrderDate(isoString) {
            if (!isoString) return '';
            const d = new Date(isoString);
            if (Number.isNaN(d.getTime())) return '';
            return d.toLocaleDateString('en-GB', {
                day: 'numeric',
                month: 'short',
                year: 'numeric'
            });
        },

        openBundleModal(bundle) {
            this.selectedBundle = bundle;
            this.modalOpen = true;
        },

        get cartCount() {
            return this.cart.reduce((sum, item) => sum + item.quantity, 0);
        },

        get cartTotal() {
            return this.cart.reduce((sum, item) => sum + (item.price * item.quantity), 0);
        },

        addBundleToCart(bundle) {
            const existing = this.cart.find(i => i.id === bundle.id);
            if (existing) {
                existing.quantity++;
            } else {
                this.cart.push({ id: bundle.id, title: bundle.title, price: bundle.bundle_price, quantity: 1 });
            }
            this.cartOpen = true;
        },

        getCustomQty(itemId) {
            return this.customQuantities[itemId] || 0;
        },

        updateCustomQty(item, delta) {
            const current = this.customQuantities[item.id] || 0;
            const next = Math.max(0, current + delta);
            this.customQuantities[item.id] = next;
        },

        addToCustomKit(item) {
            if (!this.customQuantities[item.id]) {
                this.customQuantities[item.id] = 1;
            }
        },

        get customKitCount() {
            return Object.values(this.customQuantities).reduce((a, b) => a + b, 0);
        },

        get customKitTotal() {
            return Object.entries(this.customQuantities).reduce((sum, [id, qty]) => {
                const item = this.inventoryItems.find(i => i.id === id);
                return sum + (item ? item.individual_price * qty : 0);
            }, 0);
        },

        addCustomKitToCart() {
            const itemsToAdd = Object.entries(this.customQuantities).filter(([id, qty]) => qty > 0);
            if (itemsToAdd.length === 0) return;

            let titleParts = itemsToAdd.map(([id, qty]) => {
                const item = this.inventoryItems.find(i => i.id === id);
                return `${qty}x ${item.name}`;
            });

            this.cart.push({
                id: 'custom-' + Date.now(),
                title: 'Custom Box: ' + titleParts.join(', '),
                price: this.customKitTotal,
                quantity: 1
            });

            this.customQuantities = {};
            this.cartOpen = true;
        },

        removeFromCart(index) {
            this.cart.splice(index, 1);
        },

        async transferAmazonCart() {
            const selected = this.amazonProducts.filter(p => p.selected);
            if (selected.length === 0) {
                alert('Please select at least one Amazon product first.');
                return;
            }

            let url = 'https://www.amazon.co.uk/gp/aws/cart/add.html?tag=bereadyuk-21';
            selected.forEach((prod, index) => {
                const i = index + 1;
                url += `&ASIN.${i}=${prod.asin}&Quantity.${i}=1`;
            });

            window.open(url, '_blank', 'noopener,noreferrer');
        },

        checkoutDirect() {
            if (!this.user) {
                this.cartOpen = false;
                this.openAuthModal('login');
                return;
            }
            alert(`Proceeding to secure Stripe Checkout for ${this.user.full_name} (${this.user.email})...`);
        }
    };
}
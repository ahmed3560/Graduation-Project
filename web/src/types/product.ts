
export type ProductStatus = 'draft' | 'active' | 'archived';

export type Product = {
  id: string;
  supplier_id: string;
  sku: string;
  name: string;
  description: string;
  unit: string;
  pack_size: number;
  price: string;
  currency: string;
  min_order_qty: number;
  stock_qty: number;
  image_url: string | null;
  category_id: string | null;
  status: ProductStatus;
};
# ERP Module Requirement Structure

Each ERP module is split into requirement folders. Each requirement folder should contain:

```text
models/
controllers/
routes/
```

This keeps each business requirement small enough to build independently while still sharing the module-level middleware and subscription checks.

## Sales

- `customers`
- `leads`
- `quotations`
- `orders`
- `analytics`

## Inventory

- `products`
- `warehouses`
- `purchase_orders`
- `stock_reports`

## Finance

- `chart_of_accounts`
- `invoices`
- `payments`
- `tax_management`
- `reports`

## HR

- `employee_biodata`
- `attendance`
- `leave_management`
- `payroll`
- `asset_inventory`

## Projects

- `all_projects`
- `tasks`
- `time_tracking`

## Suppliers

- `supplier_list`
- `onboarding`
- `dashboard`

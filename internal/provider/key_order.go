package provider

import "fmt"

// SetKeyOrder saves the full ordered set of API keys, including disabled
// keys, and makes the first enabled key the provider's primary key.
func SetKeyOrder(id string, order []string) error {
	p, err := Find(id)
	if err != nil {
		return err
	}
	var available []string
	keys := map[string]KeyAccount{}
	if p.Key != "" {
		keys[keyID(p.Key)] = p.first()
	}
	for _, k := range p.Keys {
		keys[keyID(k.Key)] = k
	}
	for _, k := range p.KeyList() {
		available = append(available, k.ID)
	}
	if err := validateKeyOrder(available, order); err != nil {
		return err
	}
	if keys[order[0]].Off {
		return fmt.Errorf("turn this key on before moving it first")
	}
	p.setFirst(keys[order[0]])
	p.Keys = nil
	for _, ref := range order[1:] {
		p.Keys = append(p.Keys, keys[ref])
	}
	return Save(*p)
}

func validateKeyOrder(available, order []string) error {
	if len(available) != len(order) || len(order) == 0 {
		return fmt.Errorf("keys changed; reopen the provider and try again")
	}
	ids := make(map[string]bool, len(available))
	for _, id := range available {
		ids[id] = true
	}
	for _, id := range order {
		if !ids[id] {
			return fmt.Errorf("unknown or repeated key; reopen the provider and try again")
		}
		delete(ids, id)
	}
	return nil
}

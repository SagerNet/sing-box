package cachefile

import (
	"bytes"
	"net/netip"
	"os"

	"github.com/sagernet/bbolt"
	"github.com/sagernet/sing-box/adapter"
)

const fakeipBucketPrefix = "fakeip_"

var (
	bucketFakeIP        = []byte(fakeipBucketPrefix + "address")
	bucketFakeIPDomain4 = []byte(fakeipBucketPrefix + "domain4")
	bucketFakeIPDomain6 = []byte(fakeipBucketPrefix + "domain6")
	keyMetadata         = []byte(fakeipBucketPrefix + "metadata")
)

type deletedFakeIP struct {
	address netip.Addr
	domain  string
}

func (c *CacheFile) loadFakeIP(db *bbolt.DB) error {
	fakeIPDomain := make(map[netip.Addr]string)
	fakeIPAddress4 := make(map[string]netip.Addr)
	fakeIPAddress6 := make(map[string]netip.Addr)
	err := db.View(func(tx *bbolt.Tx) error {
		addressBucket := tx.Bucket(bucketFakeIP)
		if addressBucket == nil {
			return nil
		}
		err := addressBucket.ForEach(func(key, value []byte) error {
			if bytes.Equal(key, keyMetadata) {
				return nil
			}
			address, ok := netip.AddrFromSlice(key)
			if !ok || len(value) == 0 {
				return nil
			}
			fakeIPDomain[address] = string(value)
			return nil
		})
		if err != nil {
			return err
		}
		if domain4Bucket := tx.Bucket(bucketFakeIPDomain4); domain4Bucket != nil {
			err = domain4Bucket.ForEach(func(key, value []byte) error {
				address, ok := netip.AddrFromSlice(value)
				if !ok || !address.Is4() || len(key) == 0 {
					return nil
				}
				domain := string(key)
				if fakeIPDomain[address] == domain {
					fakeIPAddress4[domain] = address
				}
				return nil
			})
			if err != nil {
				return err
			}
		}
		if domain6Bucket := tx.Bucket(bucketFakeIPDomain6); domain6Bucket != nil {
			err = domain6Bucket.ForEach(func(key, value []byte) error {
				address, ok := netip.AddrFromSlice(value)
				if !ok || !address.Is6() || len(key) == 0 {
					return nil
				}
				domain := string(key)
				if fakeIPDomain[address] == domain {
					fakeIPAddress6[domain] = address
				}
				return nil
			})
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	c.fakeIPAccess.Lock()
	c.fakeIPDomain = fakeIPDomain
	c.fakeIPAddress4 = fakeIPAddress4
	c.fakeIPAddress6 = fakeIPAddress6
	c.fakeIPAccess.Unlock()
	return nil
}

func (c *CacheFile) FakeIPMetadata() *adapter.FakeIPMetadata {
	var metadata adapter.FakeIPMetadata
	err := c.view(func(tx *bbolt.Tx) error {
		bucket := tx.Bucket(bucketFakeIP)
		if bucket == nil {
			return os.ErrNotExist
		}
		metadataBinary := bucket.Get(keyMetadata)
		if len(metadataBinary) == 0 {
			return os.ErrInvalid
		}
		return metadata.UnmarshalBinary(metadataBinary)
	})
	if err != nil {
		return nil
	}
	return &metadata
}

func (c *CacheFile) FakeIPSaveMetadata(metadata *adapter.FakeIPMetadata) error {
	return c.batch(func(tx *bbolt.Tx) error {
		return putFakeIPMetadata(tx, metadata)
	})
}

func (c *CacheFile) FakeIPReserve(metadata *adapter.FakeIPMetadata, current netip.Addr, reservedEnd netip.Addr) error {
	var deleted []deletedFakeIP
	err := c.batch(func(tx *bbolt.Tx) error {
		deleted = nil
		err := putFakeIPMetadata(tx, metadata)
		if err != nil {
			return err
		}
		var deleteErr error
		deleted, deleteErr = deleteFakeIPRange(tx, current, reservedEnd)
		return deleteErr
	})
	if err != nil {
		return err
	}
	if len(deleted) > 0 {
		c.fakeIPAccess.Lock()
		for _, item := range deleted {
			delete(c.fakeIPDomain, item.address)
			if item.address.Is4() {
				if c.fakeIPAddress4[item.domain] == item.address {
					delete(c.fakeIPAddress4, item.domain)
				}
			} else {
				if c.fakeIPAddress6[item.domain] == item.address {
					delete(c.fakeIPAddress6, item.domain)
				}
			}
		}
		c.fakeIPAccess.Unlock()
	}
	return nil
}

func putFakeIPMetadata(tx *bbolt.Tx, metadata *adapter.FakeIPMetadata) error {
	bucket, err := tx.CreateBucketIfNotExists(bucketFakeIP)
	if err != nil {
		return err
	}
	metadataBinary, err := metadata.MarshalBinary()
	if err != nil {
		return err
	}
	return bucket.Put(keyMetadata, metadataBinary)
}

func deleteFakeIPRange(tx *bbolt.Tx, current netip.Addr, reservedEnd netip.Addr) ([]deletedFakeIP, error) {
	bucket := tx.Bucket(bucketFakeIP)
	if bucket == nil {
		return nil, nil
	}
	var domainBucket *bbolt.Bucket
	if current.Is4() {
		domainBucket = tx.Bucket(bucketFakeIPDomain4)
	} else {
		domainBucket = tx.Bucket(bucketFakeIPDomain6)
	}
	from := current.AsSlice()
	to := reservedEnd.AsSlice()
	wrapped := bytes.Compare(to, from) <= 0
	var addresses, domains [][]byte
	cursor := bucket.Cursor()
	for key, value := cursor.Seek(from); key != nil; key, value = cursor.Next() {
		if !wrapped && bytes.Compare(key, to) > 0 {
			break
		}
		if len(key) == len(from) && !bytes.Equal(key, from) {
			addresses = append(addresses, key)
			domains = append(domains, value)
		}
	}
	if wrapped {
		for key, value := cursor.First(); key != nil && bytes.Compare(key, to) <= 0; key, value = cursor.Next() {
			if len(key) == len(from) {
				addresses = append(addresses, key)
				domains = append(domains, value)
			}
		}
	}
	deleted := make([]deletedFakeIP, 0, len(addresses))
	for i, address := range addresses {
		if parsed, ok := netip.AddrFromSlice(address); ok {
			deleted = append(deleted, deletedFakeIP{
				address: parsed,
				domain:  string(domains[i]),
			})
		}
		err := bucket.Delete(address)
		if err != nil {
			return nil, err
		}
		if domainBucket != nil && bytes.Equal(domainBucket.Get(domains[i]), address) {
			err = domainBucket.Delete(domains[i])
			if err != nil {
				return nil, err
			}
		}
	}
	return deleted, nil
}

func (c *CacheFile) FakeIPStore(address netip.Addr, domain string) error {
	err := c.batch(func(tx *bbolt.Tx) error {
		return putFakeIP(tx, address, domain)
	})
	if err != nil {
		return err
	}
	c.fakeIPAccess.Lock()
	if oldDomain, loaded := c.fakeIPDomain[address]; loaded && oldDomain != domain {
		if address.Is4() {
			if c.fakeIPAddress4[oldDomain] == address {
				delete(c.fakeIPAddress4, oldDomain)
			}
		} else {
			if c.fakeIPAddress6[oldDomain] == address {
				delete(c.fakeIPAddress6, oldDomain)
			}
		}
	}
	if address.Is4() {
		if oldAddress, loaded := c.fakeIPAddress4[domain]; loaded && oldAddress != address {
			delete(c.fakeIPDomain, oldAddress)
		}
		c.fakeIPAddress4[domain] = address
	} else {
		if oldAddress, loaded := c.fakeIPAddress6[domain]; loaded && oldAddress != address {
			delete(c.fakeIPDomain, oldAddress)
		}
		c.fakeIPAddress6[domain] = address
	}
	c.fakeIPDomain[address] = domain
	c.fakeIPAccess.Unlock()
	return nil
}

func putFakeIP(tx *bbolt.Tx, address netip.Addr, domain string) error {
	addressBucket, err := tx.CreateBucketIfNotExists(bucketFakeIP)
	if err != nil {
		return err
	}
	addressBytes := address.AsSlice()
	oldDomain := addressBucket.Get(addressBytes)
	var domainBucket *bbolt.Bucket
	if address.Is4() {
		domainBucket, err = tx.CreateBucketIfNotExists(bucketFakeIPDomain4)
	} else {
		domainBucket, err = tx.CreateBucketIfNotExists(bucketFakeIPDomain6)
	}
	if err != nil {
		return err
	}
	if oldDomain != nil && !bytes.Equal(oldDomain, []byte(domain)) && bytes.Equal(domainBucket.Get(oldDomain), addressBytes) {
		err = domainBucket.Delete(oldDomain)
		if err != nil {
			return err
		}
	}
	if oldAddress := domainBucket.Get([]byte(domain)); oldAddress != nil && !bytes.Equal(oldAddress, addressBytes) {
		err = addressBucket.Delete(oldAddress)
		if err != nil {
			return err
		}
	}
	err = addressBucket.Put(addressBytes, []byte(domain))
	if err != nil {
		return err
	}
	return domainBucket.Put([]byte(domain), addressBytes)
}

func (c *CacheFile) FakeIPLoad(address netip.Addr) (string, bool) {
	c.fakeIPAccess.RLock()
	domain, loaded := c.fakeIPDomain[address]
	c.fakeIPAccess.RUnlock()
	return domain, loaded
}

func (c *CacheFile) FakeIPLoadDomain(domain string, isIPv6 bool) (netip.Addr, bool) {
	c.fakeIPAccess.RLock()
	defer c.fakeIPAccess.RUnlock()
	if isIPv6 {
		address, loaded := c.fakeIPAddress6[domain]
		return address, loaded
	}
	address, loaded := c.fakeIPAddress4[domain]
	return address, loaded
}

func (c *CacheFile) FakeIPReset() error {
	err := c.batch(func(tx *bbolt.Tx) error {
		for _, bucketName := range [][]byte{bucketFakeIP, bucketFakeIPDomain4, bucketFakeIPDomain6} {
			if tx.Bucket(bucketName) == nil {
				continue
			}
			err := tx.DeleteBucket(bucketName)
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	c.fakeIPAccess.Lock()
	clear(c.fakeIPDomain)
	clear(c.fakeIPAddress4)
	clear(c.fakeIPAddress6)
	c.fakeIPAccess.Unlock()
	return nil
}
